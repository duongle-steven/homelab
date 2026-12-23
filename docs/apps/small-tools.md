# Small tools

Three pages that need no account and keep nothing.

## PairDrop: send a file to the device beside you

Like AirDrop, but between any phones and computers.

1. Open `drop.<domain>` on **both** devices, at home (or both on Tailscale). Each gets a funny name.
2. On the one with the file, press the **other device's name** and choose the file.
3. On the other one, accept it.

Keep both pages open until it is done. Nothing is stored on the homelab. If the other device does not appear, reload both
pages and check they are on the same Wi-Fi.

## Excalidraw: draw something

Open `draw.<domain>`, from anywhere, and draw: shapes, arrows and text that look hand-made.

**Your drawing lives only in that browser.** To keep it, open the menu at the top left and choose **Save to…**, which
gives a file you can open again later; **Export image…** makes a picture to send.

## Speedtest: is it the Wi-Fi?

Open `speedtest.<domain>` and press **Start**. It measures the speed between your device and the homelab, **not** the
internet. A low number means your Wi-Fi is the slow part: try again closer to the router. A high number while websites
are still slow points at the internet connection.
