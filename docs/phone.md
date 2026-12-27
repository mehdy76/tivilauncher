# Phone

A phone on the same network can be a remote, a keyboard and a microphone, from a
page that the launcher serves. Nothing listens until somebody opens Menu >
Settings > Remote and keyboard > Phone as a remote; "Disconnect every phone", there, stops it again.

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

The server is on port 8443, on one address of the PC: the one of the
default route of Windows, passing over a VPN, unless another one is chosen under the
QR code. The choice is the network card, so it outlives a new address; if the card
is gone, the default comes back. The setup opens it in Windows Firewall to the local subnet, on private networks only, and
uninstalling closes it. The launcher checks this when the screen of the QR code
opens and when another address is chosen: if no rule lets it in, it asks for an
administrator and adds the rule. That question needs a mouse or a keyboard. On a
network that Windows calls public, Windows asks instead, maybe behind the launcher.

There is one certificate for each address. They and the pairing are
encrypted in `phone-ADDRESS.cert` and `phone.token`, in `%LOCALAPPDATA%\TiviLauncher`.

Checked on an iPhone (Safari 27.3, 2026-12-26): the certificate, the
keys, the microphone, and WebSocket. **Not checked**: the page installed on the
home screen, Android, and typing into YouTube or Jellyfin.
