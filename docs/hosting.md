# Hosting at home

**English** · [Deutsch](hosting.de.md)

## Open the website

| From | Address |
|---|---|
| The same computer | `http://localhost:3010` |
| Another device at home | `http://<IP of the computer>:3010`, for example `http://192.168.1.20:3010` |
| Outside your home | see [The website from the internet](#the-website-from-the-internet) |

`localhost` always means the device you are on. On your phone it is the phone, not your PC. The apps need the IP address as well.

The IP address of the computer: on Windows run `ipconfig` and look for *IPv4 Address*, on Linux run `hostname -I`. Your router also lists it. Give the computer a fixed address in the router (often called *DHCP reservation*), otherwise it can change.

Other devices see nothing? Allow BeamServ-UI through the firewall. Windows asks at the first start, choose *Private networks*. On Linux with ufw: `sudo ufw allow 3010/tcp`.

## Let friends join

The game uses port **30814, TCP and UDP**. Each further server has its own port.

1. In your router, forward the port to the IP address of the computer, for TCP and UDP.
2. Allow it in the firewall. Windows asks when the BeamMP server starts for the first time. On Linux: `sudo ufw allow 30814`.
3. Test it from outside, for example with your phone on mobile data. From your own Wi-Fi it often fails even when everything is right, because many routers do not support connecting to their own public address.

## Still not reachable?

| Cause | How to tell | What helps |
|---|---|---|
| Forwarding points to the wrong device | The IP in the forwarding is not the current one of the computer | Fix the forwarding, give the computer a fixed address |
| Firewall | Works with the firewall switched off for a moment | Allow the port |
| CGNAT | The internet address your router shows differs from the one on a site like *whatismyip*, or it starts with `100.64.` to `100.127.` | Ask your provider for a public IPv4 address, often free. Otherwise use a tunnel, see below |
| DS-Lite | Your router names it. Common with cable and some fibre connections | Same as CGNAT |
| Mobile internet | 4G and 5G routers almost always use CGNAT | Tunnel |
| Two routers in a row | The internet address of your router is private (`192.168.…`, `10.…`, `172.16.…` to `172.31.…`) | Forward the port on both, or switch the first one to bridge mode |

With CGNAT, nobody can reach you from outside, whatever you set up. A tunnel helps: a small rented server (VPS) forwards port 30814 to your computer over WireGuard. Tunnel services work too, as long as they forward UDP.

## The website from the internet

Do not forward port 3010 as it is. The connection is not encrypted, so passwords would cross the internet as plain text.

- **Only for you and your admins:** use a VPN like Tailscale or WireGuard. Nothing needs to be opened in the router.
- **With a domain:** put a reverse proxy with HTTPS in front. It must allow WebSockets and requests of at least 10 MB.
  - Caddy gets the certificate by itself:
    ```
    beam.example.com {
        reverse_proxy 127.0.0.1:3010
    }
    ```
  - Nginx Proxy Manager: proxy host with scheme `http` and port `3010`, switch on **Websockets Support**, request a certificate under **SSL** and switch on **Force SSL**.
  - Then set `ORIGIN` to the address, for example `https://beam.example.com`, see [Settings](configuration.md). BeamServ-UI then only accepts requests from there and sends cookies over HTTPS only.

Large downloads make your router crash? Set a limit under **Server → Website → Download speed**.
