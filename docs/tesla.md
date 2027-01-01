# Tesla

Shows the battery, the range and the temperatures of a Tesla, and sets its climate and its
heated seats, from the TV or a paired phone. The home screen tells the battery opposite the
weather. It can neither unlock the car nor start it, and never asks where it is.

## Set up

Tesla asks each user for an application of their own, and a site to show a public key.

1. On [developer.tesla.com](https://developer.tesla.com/), create an application. Allowed
   origin: `https://your-site`. Redirect address: `http://localhost:47391/callback`. Scopes:
   vehicle information and vehicle commands.
2. In Settings > Tesla, or on the phone in Controls > Car > Car settings, write the site, the
   Client ID and the Client Secret.
3. Make the key file, and publish it at
   `https://your-site/.well-known/appspecific/com.tesla.3p.public-key.pem`.
4. Sign in. From the TV, the page of Tesla opens in the browser of the PC. From the phone, it
   opens there and ends on a page that cannot load: paste its address back.
5. Add the key to the car, once, with the phone that has the Tesla app: scan the code of the
   TV, or press the button on the phone.

## What it costs

Tesla bills each reading, order and waking, after a monthly credit of $10 for a personal
application. So the home screen reads the cached state every 30 minutes, the screen of the car
reads it live every minute for 10 minutes after the last press, and presses are grouped into
one order. Only an order or "Wake the car" wakes it.

## How it works

- `internal/tesla` calls the Fleet API, and signs the orders with the library of Tesla,
  `vehicle-command`. The codes, the private key and the tokens are in `tesla.secret`, which only
  the same Windows account can decrypt. They are never given to the TV page or to a phone.
- A refresh token is used once: the next one is saved at once.
- Heated seats only work with the climate, which comes on with them.

## To check with a real car

Nothing here has met a real car yet: the tests use a fake server.

- [ ] The whole setup, from the TV and from a phone.
- [ ] Battery, range and temperatures are those of the Tesla app.
- [ ] Climate, temperature, each seat; then the same with the car asleep.
- [ ] The home screen does not keep the car awake.
