# Stats for nerds

Menu > Settings > System > Stats for nerds: what the PC is doing, in a panel over the home
screen or the application. Arrows alone use it:

- up and down change the page: overview, processor, memory, network, disk,
  programs;
- on "Programs", Right or OK enters the list. There, left and right change the
  sort, Back returns to the pages;
- OK on a program offers to end it, with "Cancel" focused.

`internal/stats` asks Windows directly (`NtQuerySystemInformation`, the
performance counters by their English names, DXGI): no PowerShell, no WMI, no
administrator rights, no driver. It looks once a second while the panel asks, and
releases everything 4 seconds after the last time. A value that cannot be read
shows as "—", never as 0. There is no temperature: without a driver or
administrator rights Windows only gives that of an ACPI zone, which on most PCs
is not that of the processor.

A program can be ended only if each of its processes belongs to the user and is
not of Windows (under the Windows folder, critical or in the session of the
services), not of TiviLauncher, and not run as administrator. Go checks this again
when it ends them, with the time each one started, so that a number given to
another process is left alone. It is not asked to close: what it has not saved is
lost.

Cost, measured on a Ryzen 7 3800X with about 110 programs: 1.7 % of one core,
23 ms a second, under 1 MB; the first look takes about 1 s to open the counters.

## Checklist on the TV

- The graphs fill from the right and the numbers are close to the Task Manager's:
  processor, memory, graphics card, network, disk.
- Over YouTube, Menu > Settings > Stats: the video stays under the panel, and Back,
  Back returns to it.
- End a program that you opened: it stops. Explorer, TiviLauncher and a program
  run as administrator do not offer it.
- Readable from the sofa in the three themes.
- On the NUC, once closed, `tivilauncher.exe` costs what it did before.
