<#
.SYNOPSIS
    Guided capture of the codes sent by each button of a Bluetooth LE remote.
.DESCRIPTION
    For every button, records three layers:
      1. DESCRIPTOR - keys declared by the remote (once, at startup)
      2. WINDOWS    - what Windows exposes to applications (Raw Input)
      3. BLE        - raw Bluetooth notifications (ETW trace, requires elevation)
    A button visible in BLE but not in WINDOWS is dropped by the Windows HID driver.

    Nothing is remapped or installed. Temporary traces are deleted after each step.
    WARNING: the BLE layer sees every Bluetooth LE device of the PC. Do not type on
    a Bluetooth keyboard while the capture is running.

    By default Windows masks the content of HID reports in its Bluetooth traces.
    -EnableFullTrace lifts that masking, -DisableFullTrace restores the default.
    SECURITY: while enabled, any elevated process can read the traffic of Bluetooth
    devices, including Bluetooth keyboard keystrokes and pairing keys.
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\Probe-Remote.ps1 -EnableFullTrace
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\Probe-Remote.ps1
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\Probe-Remote.ps1 -DisableFullTrace
#>
[CmdletBinding(DefaultParameterSetName = 'Capture')]
param(
    [Parameter(Mandatory, ParameterSetName = 'Enable')]
    [switch]$EnableFullTrace,
    [Parameter(Mandatory, ParameterSetName = 'Disable')]
    [switch]$DisableFullTrace,
    [string]$LogPath = (Join-Path $PSScriptRoot 'remote-probe.log'),
    [ValidatePattern('^[0-9A-Fa-f]{4}$')]
    [string]$VendorId = '2717',
    [string[]]$Buttons = @('POWER', 'UP', 'DOWN', 'LEFT', 'RIGHT', 'OK', 'BACK', 'HOME', 'MIC', 'VOLUME UP', 'VOLUME DOWN'),
    [ValidateRange(2, 30)]
    [int]$SecondsPerButton = 5
)

$ErrorActionPreference = 'Stop'

$bthPortKey = 'HKLM:\SYSTEM\CurrentControlSet\Services\BthPort\Parameters'
$fullTraceValues = [ordered]@{
    EtwLogSensitiveData = 1     # Keep HID report content
    MaxEtwBytes         = 0x400 # Same size as the Microsoft debug tools
    EtwDropLargeEvents  = 0
}
$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
$isElevated = ([Security.Principal.WindowsPrincipal]$identity).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)

if ($PSCmdlet.ParameterSetName -ne 'Capture') {
    if (-not $isElevated) {
        throw 'This option requires an elevated PowerShell.'
    }
    foreach ($name in $fullTraceValues.Keys) {
        if ($EnableFullTrace) {
            New-ItemProperty -Path $bthPortKey -Name $name -Value $fullTraceValues[$name] -PropertyType DWord -Force | Out-Null
        }
        else {
            Remove-ItemProperty -Path $bthPortKey -Name $name -ErrorAction SilentlyContinue
        }
    }
    Write-Host "Full Bluetooth trace enabled: $([bool]$EnableFullTrace). Restart Windows to apply."
    return
}

# Kept C# 5 compatible so it compiles with Windows PowerShell 5.1.
$source = @'
using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Windows.Forms;

/// <summary>Reads the keys declared by the HID interfaces of a given vendor.</summary>
public static class HidDescriptorReader
{
    private const int HIDP_STATUS_SUCCESS = 0x00110000;
    private const int ButtonCapsSize = 72;
    private const uint FILE_SHARE_READ_WRITE = 3;
    private const uint OPEN_EXISTING = 3;
    private static readonly IntPtr InvalidHandle = new IntPtr(-1);

    [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)]
    private static extern int CM_Get_Device_Interface_List_SizeW(out uint length, ref Guid interfaceClass, string deviceId, uint flags);

    [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)]
    private static extern int CM_Get_Device_Interface_ListW(ref Guid interfaceClass, string deviceId, [Out] char[] buffer, uint length, uint flags);

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern IntPtr CreateFileW(string path, uint access, uint share, IntPtr security, uint disposition, uint flags, IntPtr template);

    [DllImport("kernel32.dll")]
    private static extern bool CloseHandle(IntPtr handle);

    [DllImport("hid.dll")]
    private static extern void HidD_GetHidGuid(out Guid guid);

    [DllImport("hid.dll")]
    [return: MarshalAs(UnmanagedType.U1)]
    private static extern bool HidD_GetPreparsedData(IntPtr device, out IntPtr preparsedData);

    [DllImport("hid.dll")]
    [return: MarshalAs(UnmanagedType.U1)]
    private static extern bool HidD_FreePreparsedData(IntPtr preparsedData);

    [DllImport("hid.dll")]
    private static extern int HidP_GetCaps(IntPtr preparsedData, [Out] ushort[] caps);

    [DllImport("hid.dll")]
    private static extern int HidP_GetButtonCaps(int reportType, [Out] byte[] buttonCaps, ref ushort count, IntPtr preparsedData);

    public static List<string> Describe(string vendorId)
    {
        List<string> lines = new List<string>();
        Guid hidGuid;
        HidD_GetHidGuid(out hidGuid);
        uint length;
        if (CM_Get_Device_Interface_List_SizeW(out length, ref hidGuid, null, 0) != 0 || length == 0)
        {
            return lines;
        }
        char[] buffer = new char[length];
        if (CM_Get_Device_Interface_ListW(ref hidGuid, null, buffer, length, 0) != 0)
        {
            return lines;
        }
        foreach (string path in new string(buffer).Split(new[] { '\0' }, StringSplitOptions.RemoveEmptyEntries))
        {
            if (DevicePath.MatchesVendor(path, vendorId))
            {
                DescribeInterface(path, lines);
            }
        }
        return lines;
    }

    private static void DescribeInterface(string path, List<string> lines)
    {
        lines.Add(path);
        // Zero access rights: enough to query metadata, even on keyboards locked by Windows.
        IntPtr device = CreateFileW(path, 0, FILE_SHARE_READ_WRITE, IntPtr.Zero, OPEN_EXISTING, 0, IntPtr.Zero);
        if (device == InvalidHandle)
        {
            lines.Add("  cannot open, error " + Marshal.GetLastWin32Error());
            return;
        }
        IntPtr preparsedData = IntPtr.Zero;
        try
        {
            if (!HidD_GetPreparsedData(device, out preparsedData))
            {
                lines.Add("  no descriptor available");
                return;
            }
            // HIDP_CAPS is 32 USHORTs: [0]=Usage [1]=UsagePage [2]=InputReportByteLength [23]=NumberInputButtonCaps
            ushort[] caps = new ushort[32];
            if (HidP_GetCaps(preparsedData, caps) != HIDP_STATUS_SUCCESS)
            {
                lines.Add("  HidP_GetCaps failed");
                return;
            }
            lines.Add(string.Format("  collection={0:X2}:{1:X2} inputReportBytes={2}", caps[1], caps[0], caps[2]));
            ushort count = caps[23];
            if (count == 0)
            {
                return;
            }
            byte[] buttonCaps = new byte[count * ButtonCapsSize];
            if (HidP_GetButtonCaps(0, buttonCaps, ref count, preparsedData) != HIDP_STATUS_SUCCESS)
            {
                lines.Add("  HidP_GetButtonCaps failed");
                return;
            }
            for (int i = 0; i < count; i++)
            {
                // HIDP_BUTTON_CAPS: UsagePage(0) ReportID(2) IsRange(12) UsageMin(56) UsageMax(58)
                int offset = i * ButtonCapsSize;
                ushort min = BitConverter.ToUInt16(buttonCaps, offset + 56);
                ushort max = buttonCaps[offset + 12] != 0 ? BitConverter.ToUInt16(buttonCaps, offset + 58) : min;
                lines.Add(string.Format("  report={0} page=0x{1:X2} usages=0x{2:X2}-0x{3:X2}",
                    buttonCaps[offset + 2], BitConverter.ToUInt16(buttonCaps, offset), min, max));
            }
        }
        finally
        {
            if (preparsedData != IntPtr.Zero)
            {
                HidD_FreePreparsedData(preparsedData);
            }
            CloseHandle(device);
        }
    }
}

public static class DevicePath
{
    // USB paths use "VID_xxxx"; Bluetooth LE paths use "VID&ssxxxx" (ss = vendor ID source).
    public static bool MatchesVendor(string path, string vendorId)
    {
        string upper = path.ToUpperInvariant();
        string id = vendorId.ToUpperInvariant();
        return upper.Contains("VID_" + id) || upper.Contains("VID&01" + id) || upper.Contains("VID&02" + id);
    }
}

/// <summary>Records Bluetooth traffic to a temporary ETW file and extracts GATT notifications.</summary>
public sealed class BleTrace
{
    private const string SessionName = "RemoteProbeBle";
    private const string BthPortProvider = "{8a1f9517-3a8c-4a9e-a018-4f17a200f277}";
    private const int MaxAttributePayload = 247;
    private const int KeyboardReportLength = 8;

    // Keyboard page (0x07) usages sent by Xiaomi remotes.
    private static readonly Dictionary<byte, string> KnownUsages = new Dictionary<byte, string>
    {
        { 0x28, "OK" }, { 0x3E, "MIC" }, { 0x4A, "HOME" },
        { 0x4F, "RIGHT" }, { 0x50, "LEFT" }, { 0x51, "DOWN" }, { 0x52, "UP" },
        { 0x65, "MENU" }, { 0x66, "POWER" }, { 0x80, "VOLUME UP" }, { 0x81, "VOLUME DOWN" }, { 0xF1, "BACK" }
    };

    private string tracePath;

    /// <returns>Null on success, otherwise the error message.</returns>
    public string Start()
    {
        RunLogman("stop " + SessionName + " -ets"); // Clear a session left by an aborted run.
        string path = Path.Combine(Path.GetTempPath(), "remote-probe-" + Guid.NewGuid().ToString("N") + ".etl");
        string error = RunLogman(string.Format(
            "start {0} -p {1} 0xffffffffffffffff 0xff -o \"{2}\" -ets", SessionName, BthPortProvider, path));
        tracePath = error == null ? path : null;
        return error;
    }

    public List<string> Stop()
    {
        if (tracePath == null)
        {
            return new List<string>();
        }
        string path = tracePath;
        tracePath = null;
        RunLogman("stop " + SessionName + " -ets");
        try
        {
            return File.Exists(path)
                ? ExtractNotifications(File.ReadAllBytes(path))
                : new List<string> { "trace file missing" };
        }
        finally
        {
            File.Delete(path);
        }
    }

    // L2CAP frame on the ATT channel: length(2) cid=0x0004(2) opcode=0x1B attributeHandle(2) value(n)
    public static List<string> ExtractNotifications(byte[] data)
    {
        List<string> found = new List<string>();
        for (int i = 0; i + 7 < data.Length; i++)
        {
            if (data[i + 2] != 0x04 || data[i + 3] != 0x00 || data[i + 4] != 0x1B)
            {
                continue;
            }
            int attributeLength = data[i] | (data[i + 1] << 8);
            if (attributeLength < 4 || attributeLength > MaxAttributePayload || i + 4 + attributeLength > data.Length)
            {
                continue;
            }
            int handle = data[i + 5] | (data[i + 6] << 8);
            found.Add(string.Format("handle=0x{0:X4} value={1}{2}", handle,
                BitConverter.ToString(data, i + 7, attributeLength - 3), DecodeKeys(data, i + 7, attributeLength - 3)));
            i += 3 + attributeLength;
        }
        return found;
    }

    // Keyboard report: modifiers(1) followed by the pressed key codes.
    private static string DecodeKeys(byte[] data, int offset, int length)
    {
        if (length != KeyboardReportLength)
        {
            return string.Empty;
        }
        List<string> keys = new List<string>();
        for (int i = offset + 1; i < offset + length; i++)
        {
            string name;
            if (data[i] != 0)
            {
                keys.Add(KnownUsages.TryGetValue(data[i], out name) ? name : string.Format("0x{0:X2}", data[i]));
            }
        }
        return " -> " + (keys.Count == 0 ? "released" : string.Join(" + ", keys.ToArray()));
    }

    private static string RunLogman(string arguments)
    {
        ProcessStartInfo info = new ProcessStartInfo("logman.exe", arguments)
        {
            UseShellExecute = false,
            CreateNoWindow = true,
            RedirectStandardOutput = true
        };
        using (Process process = Process.Start(info))
        {
            string text = process.StandardOutput.ReadToEnd();
            process.WaitForExit();
            return process.ExitCode == 0 ? null : text.Trim();
        }
    }
}

public sealed class RemoteProbeForm : Form
{
    private const int WM_INPUT = 0x00FF;
    private const uint RID_INPUT = 0x10000003;
    private const uint RIDI_DEVICENAME = 0x20000007;
    private const uint RIDEV_PAGEONLY = 0x00000020;
    private const uint RIDEV_INPUTSINK = 0x00000100;
    private const uint RIM_TYPEKEYBOARD = 1;
    private const uint RIM_TYPEHID = 2;
    private const uint RAW_INPUT_ERROR = 0xFFFFFFFF;
    private const int MaxNotificationsPerStep = 20;

    [StructLayout(LayoutKind.Sequential)]
    private struct RAWINPUTDEVICE
    {
        public ushort UsagePage;
        public ushort Usage;
        public uint Flags;
        public IntPtr Target;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct RAWINPUTHEADER
    {
        public uint Type;
        public uint Size;
        public IntPtr Device;
        public IntPtr WParam;
    }

    [DllImport("user32.dll", SetLastError = true)]
    private static extern bool RegisterRawInputDevices(RAWINPUTDEVICE[] devices, uint count, uint size);

    [DllImport("user32.dll", SetLastError = true)]
    private static extern uint GetRawInputData(IntPtr input, uint command, IntPtr data, ref uint size, uint headerSize);

    [DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Unicode, EntryPoint = "GetRawInputDeviceInfoW")]
    private static extern uint GetRawInputDeviceInfo(IntPtr device, uint command, IntPtr data, ref uint size);

    private readonly string vendorId;
    private readonly List<string> steps = new List<string>();
    private readonly int stepMilliseconds;
    private readonly bool traceEnabled;
    private readonly BleTrace trace = new BleTrace();
    private readonly Timer timer = new Timer();
    private readonly Label prompt;
    private readonly Button startButton;
    private readonly TextBox output;
    private readonly StreamWriter log;
    private int stepIndex = -1;
    private bool finished;

    public RemoteProbeForm(string logPath, string vendorId, string[] buttons, int secondsPerButton, bool traceEnabled)
    {
        this.vendorId = vendorId;
        this.traceEnabled = traceEnabled;
        stepMilliseconds = secondsPerButton * 1000;
        steps.Add("ANY BUTTON (wake-up)");
        steps.AddRange(buttons);

        Text = "Remote probe";
        ClientSize = new Size(1100, 700);
        prompt = new Label
        {
            Dock = DockStyle.Top,
            Height = 130,
            TextAlign = ContentAlignment.MiddleCenter,
            Font = new Font("Segoe UI", 32f, FontStyle.Bold),
            Text = "Take the remote, then click Start"
        };
        startButton = new Button { Dock = DockStyle.Top, Height = 50, Text = "Start" };
        startButton.Click += delegate { startButton.Enabled = false; BeginNextStep(); };
        output = new TextBox
        {
            Multiline = true,
            ReadOnly = true,
            Dock = DockStyle.Fill,
            ScrollBars = ScrollBars.Vertical,
            Font = new Font("Consolas", 11f)
        };
        Controls.Add(output);
        Controls.Add(startButton);
        Controls.Add(prompt);
        timer.Interval = stepMilliseconds;
        timer.Tick += delegate { CompleteStep(); BeginNextStep(); };
        log = new StreamWriter(logPath, false, new UTF8Encoding(false)) { AutoFlush = true };
    }

    protected override void OnHandleCreated(EventArgs e)
    {
        base.OnHandleCreated(e);
        RAWINPUTDEVICE[] devices =
        {
            CreateFilter(0x01, 0x06, 0),              // Keyboard
            CreateFilter(0x01, 0x05, 0),              // Gamepad
            CreateFilter(0x01, 0x80, 0),              // System control
            CreateFilter(0x0C, 0x00, RIDEV_PAGEONLY)  // Whole consumer page
        };
        if (!RegisterRawInputDevices(devices, (uint)devices.Length, (uint)Marshal.SizeOf(typeof(RAWINPUTDEVICE))))
        {
            throw new Win32Exception(Marshal.GetLastWin32Error());
        }
    }

    protected override void OnShown(EventArgs e)
    {
        base.OnShown(e);
        Write("=== DESCRIPTOR ===");
        List<string> description = HidDescriptorReader.Describe(vendorId);
        if (description.Count == 0)
        {
            Write("no HID interface found for vendor " + vendorId + " (is the remote connected?)");
        }
        description.ForEach(Write);
        if (!traceEnabled)
        {
            Write("BLE layer disabled: not elevated");
        }
    }

    protected override void WndProc(ref Message m)
    {
        if (m.Msg == WM_INPUT)
        {
            HandleRawInput(m.LParam);
        }
        base.WndProc(ref m);
    }

    // Swallow keys locally so the window does not react to the remote.
    protected override bool ProcessCmdKey(ref Message msg, Keys keyData)
    {
        return true;
    }

    protected override void OnFormClosing(FormClosingEventArgs e)
    {
        timer.Stop();
        trace.Stop();
        base.OnFormClosing(e);
    }

    protected override void Dispose(bool disposing)
    {
        if (disposing)
        {
            timer.Dispose();
            log.Dispose();
        }
        base.Dispose(disposing);
    }

    private void BeginNextStep()
    {
        stepIndex++;
        if (stepIndex >= steps.Count)
        {
            finished = true;
            prompt.Text = "Done - close this window";
            return;
        }
        prompt.Text = "Wait...";
        prompt.Refresh();
        Write("=== " + steps[stepIndex] + " ===");
        if (traceEnabled)
        {
            string error = trace.Start();
            if (error != null)
            {
                Write("BLE      trace error: " + error);
            }
        }
        prompt.Text = "Press once: " + steps[stepIndex];
        timer.Start();
    }

    private void CompleteStep()
    {
        timer.Stop();
        List<string> notifications = trace.Stop();
        if (traceEnabled && notifications.Count == 0)
        {
            Write("BLE      nothing received");
        }
        for (int i = 0; i < notifications.Count && i < MaxNotificationsPerStep; i++)
        {
            Write("BLE      " + notifications[i]);
        }
        if (notifications.Count > MaxNotificationsPerStep)
        {
            Write("BLE      ... " + (notifications.Count - MaxNotificationsPerStep) + " more");
        }
    }

    private RAWINPUTDEVICE CreateFilter(ushort usagePage, ushort usage, uint extraFlags)
    {
        return new RAWINPUTDEVICE
        {
            UsagePage = usagePage,
            Usage = usage,
            Flags = RIDEV_INPUTSINK | extraFlags,
            Target = Handle
        };
    }

    private void HandleRawInput(IntPtr inputHandle)
    {
        if (stepIndex < 0 || finished)
        {
            return;
        }
        uint headerSize = (uint)Marshal.SizeOf(typeof(RAWINPUTHEADER));
        uint size = 0;
        GetRawInputData(inputHandle, RID_INPUT, IntPtr.Zero, ref size, headerSize);
        if (size == 0)
        {
            return;
        }
        IntPtr buffer = Marshal.AllocHGlobal((int)size);
        try
        {
            if (GetRawInputData(inputHandle, RID_INPUT, buffer, ref size, headerSize) == RAW_INPUT_ERROR)
            {
                return;
            }
            RAWINPUTHEADER header = (RAWINPUTHEADER)Marshal.PtrToStructure(buffer, typeof(RAWINPUTHEADER));
            // Never log other keyboards.
            if (!DevicePath.MatchesVendor(GetDeviceName(header.Device), vendorId))
            {
                return;
            }
            IntPtr body = IntPtr.Add(buffer, (int)headerSize);
            if (header.Type == RIM_TYPEKEYBOARD)
            {
                LogKeyboard(body);
            }
            else if (header.Type == RIM_TYPEHID)
            {
                LogHid(body);
            }
        }
        finally
        {
            Marshal.FreeHGlobal(buffer);
        }
    }

    // RAWKEYBOARD layout: MakeCode(0) Flags(2) Reserved(4) VKey(6)
    private void LogKeyboard(IntPtr body)
    {
        ushort scanCode = (ushort)Marshal.ReadInt16(body, 0);
        ushort flags = (ushort)Marshal.ReadInt16(body, 2);
        ushort virtualKey = (ushort)Marshal.ReadInt16(body, 6);
        Write(string.Format("WINDOWS  key {0,-4} vk=0x{1:X2} ({2}) scan=0x{3:X2} flags=0x{4:X}",
            (flags & 1) == 0 ? "DOWN" : "UP", virtualKey, (Keys)virtualKey, scanCode, flags));
    }

    // RAWHID layout: SizeHid(0) Count(4) followed by Count reports of SizeHid bytes
    private void LogHid(IntPtr body)
    {
        int reportSize = Marshal.ReadInt32(body, 0);
        int reportCount = Marshal.ReadInt32(body, 4);
        for (int i = 0; i < reportCount; i++)
        {
            byte[] report = new byte[reportSize];
            Marshal.Copy(IntPtr.Add(body, 8 + i * reportSize), report, 0, reportSize);
            Write("WINDOWS  hid report " + BitConverter.ToString(report));
        }
    }

    private static string GetDeviceName(IntPtr device)
    {
        uint length = 0;
        GetRawInputDeviceInfo(device, RIDI_DEVICENAME, IntPtr.Zero, ref length);
        if (length == 0)
        {
            return string.Empty;
        }
        IntPtr buffer = Marshal.AllocHGlobal(((int)length + 1) * 2);
        try
        {
            return GetRawInputDeviceInfo(device, RIDI_DEVICENAME, buffer, ref length) == RAW_INPUT_ERROR
                ? string.Empty
                : Marshal.PtrToStringUni(buffer) ?? string.Empty;
        }
        finally
        {
            Marshal.FreeHGlobal(buffer);
        }
    }

    private void Write(string message)
    {
        string line = string.Format("{0:HH:mm:ss.fff} {1}", DateTime.Now, message);
        log.WriteLine(line);
        output.AppendText(line + Environment.NewLine);
    }
}
'@

Add-Type -AssemblyName System.Windows.Forms, System.Drawing
if (-not ('RemoteProbeForm' -as [type])) {
    Add-Type -TypeDefinition $source -ReferencedAssemblies System, System.Windows.Forms, System.Drawing
}

if (-not $isElevated) {
    Write-Warning 'Not elevated: raw Bluetooth frames will not be captured.'
}
elseif ((Get-ItemProperty -Path $bthPortKey).EtwLogSensitiveData -ne 1) {
    Write-Warning 'HID reports are masked by Windows: run with -EnableFullTrace, then restart.'
}

$form = New-Object RemoteProbeForm -ArgumentList $LogPath, $VendorId, $Buttons, $SecondsPerButton, $isElevated
try {
    [System.Windows.Forms.Application]::Run($form)
}
finally {
    $form.Dispose()
}
Write-Host "Log written to $LogPath"
