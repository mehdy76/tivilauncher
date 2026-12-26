# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack
Wails v3 (WebView2) with Svelte 5, TypeScript and Vite. Set by the specification.

## Users
The household, on a sofa about 3 m from a 65-inch OLED TV, holding an 11-button
Xiaomi remote. Often in the evening, in a dim room. No keyboard, no mouse.

## Product Purpose
Turns a Windows 11 PC into a TV box. Success: switch the PC on, pick something,
watch it and come back home without ever seeing the Windows desktop.

## Positioning
Launches the official TV interfaces (YouTube, Jellyfin, later Twitch) instead of
reimplementing them, and gives them one remote.

## Operating Context
Arrows, OK and Back are the only input. Home always returns here. A home visit
lasts a few seconds: the shorter, the better.

## Capabilities and Constraints
- External applications come from a configuration file, not from code.
- Interface language, theme and layout are independent, replaceable settings.
- Running text of at least 28 px at 1080p; content at least 5 % from the edges.
- Focus visible at a glance and never signalled by colour alone.
- OLED: dark ground, no bright fixed element, dimming after 5 idle minutes.
- Motion of 150 to 250 ms, on `transform` and `opacity` only; honour reduced motion.

## Product Principles
1. One press fewer beats one feature more.
2. Something always has the focus.
3. A broken source never hides the others.
4. Errors say what happened and which button to press.
