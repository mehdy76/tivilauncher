# Stats for nerds

Menu > Settings > System > Stats for nerds: what the PC is doing, in a panel over the home
screen or the application. Arrows alone use it:

- up and down change the page: overview, screen time, processor, memory, network,
  disk, programs;
- on "Screen time", "Network" and "Disk", Right or OK enters the list under the graph. There, up
  and down choose the application, the card or the disk of the graph, Left or Back returns to the
  pages;
- on "Programs", Right or OK enters the list. There, left and right change the
  sort, Back returns to the pages;
- OK on a program offers to end it, with "Cancel" focused.

## Screen time

How long the screen was in use, each of the last 7 days, and for each application
today, over 7 days and over 30. Choosing an application shows its own days.

One thing counts at a time, so that the applications add up to the total: the one
that fills the screen, even under a menu; else the small picture in the corner; else
the page, as the tile it belongs to (Twitch, News) or as TiviLauncher. The page stops
counting 5 minutes after the last press. A black screen and a PC that sleeps do not
count.

The PC does not know that the TV is off: an application left open goes on counting
until the PC sleeps.

`internal/screentime` keeps it in `%LOCALAPPDATA%\TiviLauncher\screentime.json`, for a
year, written once a minute and on exit. It is not sent anywhere, phones included.
Deleting the file while TiviLauncher is closed starts again from zero.

## Disks and network cards

Every disk is listed with its model, the letters of its volumes, its size, the
room left on those volumes, and what is read and written. The disk of Windows
comes first and is the one shown unless another is chosen; virtual disks come
last. The letters come from the volumes themselves: the performance counters
leave some out.

Cards are those of the PC, and the virtual one that leads to the Internet when
there is one (a VPN, the switch of Hyper-V): the card of the connection first,
unplugged ones last. Loopback, filters, tunnels and other virtual cards are left
out. The speed of a link is the one of reception; `Get-NetAdapter` gives that of
emission, which differs over Wi-Fi.

The choice lasts until TiviLauncher closes. A disk or card that goes away gives
its place back to the usual one; one that arrives joins the list at the next
look.

A paired phone shows the same disks and cards, without the programs: see
[phone](phone.md).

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
- Every disk and card is listed; plugging and unplugging a USB disk adds and
  removes its row.
- Ten minutes of YouTube add ten minutes to YouTube, today. An hour on the home screen
  without pressing anything adds 5 minutes.
- Over YouTube, Menu > Settings > Stats: the video stays under the panel, and Back,
  Back returns to it.
- End a program that you opened: it stops. Explorer, TiviLauncher and a program
  run as administrator do not offer it.
- Readable from the sofa in the three themes.
- On the NUC, once closed, `tivilauncher.exe` costs what it did before.
