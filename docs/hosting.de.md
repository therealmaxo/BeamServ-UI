# Zu Hause hosten

[English](hosting.md) · **Deutsch**

## Die Website öffnen

| Von | Adresse |
|---|---|
| Demselben Computer | `http://localhost:3010` |
| Einem anderen Gerät zu Hause | `http://<IP des Computers>:3010`, zum Beispiel `http://192.168.1.20:3010` |
| Außerhalb deines Zuhauses | siehe [Die Website aus dem Internet](#die-website-aus-dem-internet) |

`localhost` ist immer das Gerät, an dem du gerade bist. Am Handy ist das das Handy, nicht dein PC. Auch die Apps brauchen deshalb die IP-Adresse.

Die IP-Adresse des Computers: Unter Windows `ipconfig` ausführen und nach *IPv4-Adresse* schauen, unter Linux `hostname -I`. Dein Router zeigt sie auch an. Gib dem Computer im Router eine feste Adresse (oft *DHCP-Reservierung* oder *immer dieselbe IP zuweisen*), sonst kann sie sich ändern.

Andere Geräte sehen nichts? Erlaube BeamServ-UI in der Firewall. Windows fragt beim ersten Start, wähle *Private Netzwerke*. Unter Linux mit ufw: `sudo ufw allow 3010/tcp`.

## Freunde mitspielen lassen

Das Spiel nutzt Port **30814, TCP und UDP**. Jeder weitere Server hat einen eigenen Port.

1. Im Router den Port an die IP-Adresse des Computers freigeben, für TCP und UDP. In der FRITZ!Box heißt das *Internet → Freigaben → Portfreigaben*.
2. In der Firewall erlauben. Windows fragt, wenn der BeamMP-Server zum ersten Mal startet. Unter Linux: `sudo ufw allow 30814`.
3. Von außen testen, zum Beispiel mit dem Handy im Mobilfunk. Aus dem eigenen WLAN klappt es oft nicht, auch wenn alles stimmt, weil viele Router die eigene öffentliche Adresse von innen nicht erreichen.

## Trotzdem nicht erreichbar?

| Ursache | Woran du es merkst | Was hilft |
|---|---|---|
| Freigabe zeigt aufs falsche Gerät | Die IP in der Freigabe ist nicht die aktuelle des Computers | Freigabe korrigieren, dem Computer eine feste Adresse geben |
| Firewall | Geht, wenn die Firewall kurz aus ist | Port erlauben |
| CGNAT | Die Internet-Adresse im Router weicht von der auf einer Seite wie *wieistmeineip.de* ab, oder sie beginnt mit `100.64.` bis `100.127.` | Beim Anbieter eine öffentliche IPv4-Adresse anfragen, oft kostenlos. Sonst ein Tunnel, siehe unten |
| DS-Lite | Steht im Router. Häufig bei Kabel und manchen Glasfaser-Anschlüssen | Wie bei CGNAT |
| Mobiles Internet | LTE- und 5G-Router nutzen fast immer CGNAT | Tunnel |
| Zwei Router hintereinander | Die Internet-Adresse deines Routers ist privat (`192.168.…`, `10.…`, `172.16.…` bis `172.31.…`) | Port in beiden freigeben, oder den ersten in den Bridge-Modus stellen |

Bei CGNAT erreicht dich von außen niemand, egal was du einstellst. Dann hilft ein Tunnel: Ein kleiner gemieteter Server (VPS) leitet Port 30814 über WireGuard an deinen Computer weiter. Tunnel-Dienste gehen auch, wenn sie UDP weiterleiten.

## Die Website aus dem Internet

Gib Port 3010 nicht einfach so frei. Die Verbindung ist nicht verschlüsselt, Passwörter gingen also lesbar durchs Internet.

- **Nur für dich und deine Admins:** ein VPN wie Tailscale oder WireGuard. Im Router muss nichts freigegeben werden.
- **Mit einer Domain:** einen Reverse Proxy mit HTTPS davorsetzen. Er muss WebSockets und Anfragen von mindestens 10 MB erlauben.
  - Caddy holt sich das Zertifikat selbst:
    ```
    beam.example.com {
        reverse_proxy 127.0.0.1:3010
    }
    ```
  - Nginx Proxy Manager: Proxy Host mit Schema `http` und Port `3010`, **Websockets Support** einschalten, unter **SSL** ein Zertifikat anfordern und **Force SSL** einschalten.
  - Danach `ORIGIN` auf die Adresse setzen, zum Beispiel `https://beam.example.com`, siehe [Einstellungen](configuration.md) (Englisch). Dann nimmt BeamServ-UI nur noch Anfragen von dort an und schickt Cookies nur über HTTPS.

Große Downloads bringen deinen Router zum Absturz? Setz unter **Server → Website → Download-Tempo** eine Grenze.
