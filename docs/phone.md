# Phone

A phone on the same network can be a remote, a keyboard and a microphone, from a
page that the launcher serves. Nothing listens until somebody opens Menu >
Settings > Phone as a remote; "Disconnect every phone", there, stops it again.

- **Pairing**: the QR code holds an address and a code, which works once, while its
  screen shows, and dies after 10 wrong tries. The phone then keeps a cookie.
- **Certificate**: browsers give the microphone to HTTPS only, so the PC makes its
  own certificate and the phone warns once. It lasts a year, or until the address
  of the PC changes: reserve that address in the router. An installed page is
  tied to it too.
- **Keyboard**: a line shown by the launcher is mirrored on the phone. Without one,
  the text is an order or a question. In another application it is typed as keys.
- **Microphone**: hold the button. The sound follows the path of the button of the
  remote, see [voice](voice.md), but no other microphone takes over.

The page has the shape of a remote and no text. A picture above the ring tells what
went wrong; tapping it gives the words, which a screen reader reads by itself. Text
is left to pairing and to the steps of the installation.

The server is on port 8443, only on the address of the local network. The setup
opens it in Windows Firewall to the local subnet, on private networks only, and
uninstalling closes it. For a launcher that was not installed, or on a network
that Windows calls public, Windows asks instead, maybe behind the launcher.

The certificate and the pairing are
encrypted in `phone.cert` and `phone.token`, in `%LOCALAPPDATA%\TiviLauncher`.

Checked on an iPhone (Safari 27.3, 2026-12-26): the certificate, the
keys, the microphone, and WebSocket. **Not checked**: the page installed on the
home screen, Android, and typing into YouTube or Jellyfin.
