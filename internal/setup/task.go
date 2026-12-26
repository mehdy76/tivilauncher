// Package setup installs the bridge as a scheduled task running elevated in the
// user's session. A Windows service would not do: it cannot reach the desktop.
package setup

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"strings"
	"text/template"
	"unicode/utf16"
)

// The account can start its tasks without being elevated, but not change them.
// Priority 4 is normal: the default of 7 would run the bridge below normal.
// Its battery settings only matter on laptops but default to not starting.
var taskTemplate = template.Must(template.New("task").Funcs(template.FuncMap{"xml": escapeXML}).Parse(
	`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.4" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>{{xml .Description}}</Description>
    <SecurityDescriptor>D:(A;;FA;;;BA)(A;;FA;;;SY)(A;;FRFX;;;{{xml .UserSID}})</SecurityDescriptor>
  </RegistrationInfo>
  <Triggers>{{if .Logon}}
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>{{xml .UserSID}}</UserId>
    </LogonTrigger>{{end}}
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>{{xml .UserSID}}</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>{{xml .RunLevel}}</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>4</Priority>
{{if .Logon}}    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>3</Count>
    </RestartOnFailure>{{end}}
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>{{xml .Command}}</Command>
      <Arguments>{{xml .Arguments}}</Arguments>
    </Exec>
  </Actions>
</Task>
`))

type taskSpec struct {
	Description string
	Logon       bool // starts at logon, instead of when the launcher asks
	UserSID     string
	RunLevel    string
	Command     string
	Arguments   string
}

// render returns the UTF-16 document that schtasks expects.
func (t taskSpec) render() ([]byte, error) {
	var text strings.Builder
	if err := taskTemplate.Execute(&text, t); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Write([]byte{0xFF, 0xFE})
	err := binary.Write(&out, binary.LittleEndian, utf16.Encode([]rune(text.String())))
	return out.Bytes(), err
}

func escapeXML(s string) (string, error) {
	var out strings.Builder
	err := xml.EscapeText(&out, []byte(s))
	return out.String(), err
}
