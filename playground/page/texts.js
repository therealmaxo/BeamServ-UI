// Files that can be put into the cloud or downloaded: ID, symbol, name
export const EXAMPLES = [
  ['mod', 'car', 'New mod'],
  ['bundle', 'package-open', 'Archive with several mods'],
  ['again', 'refresh-cw', 'New version of a mod'],
  ['map', 'map', 'Map'],
  ['broken', 'triangle-alert', 'Broken archive'],
  ['nomod', 'camera', 'Archive without a mod'],
];

// What is worth trying: symbol, title, texts
export const CHECKS = [
  [
    'rocket',
    'Setup',
    [
      'Wrong setup code is refused',
      'New server: goes through and starts',
      'Pterodactyl: key, server and folder are found',
      'Pterodactyl: a wrong key is explained',
      'Sign in with panel accounts works for boss and helper, but not for stranger',
      'Choose another language right at the start',
    ],
  ],
  [
    'key-round',
    'Sign-in',
    [
      'The needle moves calmly, also when you leave the window',
      'Without "Stay signed in" you are signed out after closing the browser',
      'The profile lists your devices, and you can sign out a single one',
      'Account friend sees only what it may',
      'Wrong passwords lock the account for a while',
    ],
  ],
  [
    'users',
    'Servers and players',
    [
      'Start, stop and restart',
      'Switch between the servers at the top',
      'Kick, ban, mute and whitelist',
      'With the whitelist on, strangers do not get in',
      'Weather, time and rules',
      'After a crash the server comes back by itself',
    ],
  ],
  [
    'package',
    'Mods',
    [
      'Upload a mod, also several at once',
      'Unpack an archive with several mods',
      'A broken archive is refused with a reason',
      'Download, delete and restore',
      'Mods from the cloud arrive by themselves',
      'Connect every kind of cloud once',
      'The cloud is away and comes back',
    ],
  ],
  [
    'bell',
    'Notifications',
    [
      'Send a test with every kind',
      'Wrong password of the mail server is explained',
      'Stop a server for a minute: it is reported, also when it is back',
      'Somebody guesses passwords',
      'Messages in another language',
    ],
  ],
  [
    'smartphone',
    'Apps and updates',
    [
      'Windows: install and uninstall',
      'Windows: move the window at the top, maximize, close',
      'Windows: connect, download a mod, close',
      'Windows: run servers on this computer',
      'Linux: the same',
      'Android: connect, upload a mod, back button, download',
      'Install the update to 99.0.0',
      'Automatic update while nobody is playing',
    ],
  ],
];

export const german = {
  Playground: 'Spielwiese',
  'Nothing here is real. Break whatever you like.': 'Hier ist nichts echt. Mach ruhig alles kaputt.',
  Start: 'Start',
  Events: 'Auslösen',
  'Server and panel': 'Server & Panel',
  Notifications: 'Nachrichten',
  Cloud: 'Cloud',
  Apps: 'Apps',
  Checklist: 'Checkliste',

  Setup: 'Einrichtung',
  Demo: 'Demo',
  'An empty BeamServ-UI, like right after the installation. Go through everything from the beginning.':
    'Ein leeres BeamServ-UI, wie direkt nach der Installation. Spiel alles von Anfang an durch.',
  'Everything is set up: two servers, mods, players, accounts, notifications and a cloud.':
    'Alles ist fertig eingerichtet: zwei Server, Mods, Spieler, Konten, Nachrichten und eine Cloud.',
  'Setup code': 'Code',
  'Open the setup': 'Einrichtung öffnen',
  'Open the demo': 'Demo öffnen',
  'Start the setup from the beginning': 'Einrichtung zurücksetzen',
  'Set up the demo again': 'Demo zurücksetzen',
  Copied: 'Kopiert',
  starting: 'startet',
  ready: 'bereit',
  'being prepared': 'wird vorbereitet',
  'set up': 'eingerichtet',
  'waiting for you': 'wartet auf dich',

  Players: 'Spieler',
  'Somebody joins': 'Jemand kommt dazu',
  'Everybody leaves': 'Alle gehen',
  'Trouble in the demo': 'Ärger in der Demo',
  'The servers crash': 'Die Server stürzen ab',
  'Somebody guesses passwords': 'Jemand rät Passwörter',
  'Mod folder is gone': 'Mod-Ordner ist weg',
  'Short breaks are not reported: a server has to be off for 1 minute, the folder for 5.':
    'Kurze Pausen werden nicht gemeldet: Ein Server muss 1 Minute aus sein, der Ordner 5 Minuten weg.',
  'Cloud cannot be reached': 'Cloud nicht erreichbar',
  'Put a file into the cloud, or download it and upload it yourself.':
    'Leg eine Datei in die Cloud, oder lade sie herunter und selbst wieder hoch.',
  'Put into the cloud': 'In die Cloud legen',
  'It is in the cloud and gets fetched soon': 'Liegt in der Cloud und wird gleich geholt',
  Download: 'Herunterladen',
  'New mod': 'Neuer Mod',
  'Archive with several mods': 'Archiv mit mehreren Mods',
  'New version of a mod': 'Neue Version eines Mods',
  Map: 'Karte',
  'Broken archive': 'Kaputtes Archiv',
  'Archive without a mod': 'Archiv ohne Mod',
  Update: 'Update',
  'New version of BeamServ-UI': 'Neue Version von BeamServ-UI',
  'BeamServ-UI then finds version 99.0.0 and can install it. Afterwards, reset to go back.':
    'BeamServ-UI findet dann Version 99.0.0 und kann sie installieren. Zurück geht es mit dem Zurücksetzen.',

  'New server': 'Neuer Server',
  Database: 'Datenbank',
  'Panel accounts': 'Panel-Konten',
  Owner: 'Besitzer',
  'Panel admin': 'Panel-Admin',
  'May only use the console': 'Darf nur die Konsole',
  'Has nothing to do with the server': 'Hat mit dem Server nichts zu tun',
  'Two-factor authentication': 'Mit Zwei-Faktor-Anmeldung',

  'Install an app and enter one of these addresses. The device must be in the same network.':
    'Installiere eine App und gib eine dieser Adressen ein. Das Gerät muss im selben Netz sein.',
  'single file': 'einzelne Datei',
  installer: 'Installer',
  portable: 'portabel, ohne Installation',
  'There are no builds here. Run deploy/build.sh first, then start the playground again.':
    'Hier liegen keine Apps. Führe zuerst deploy/build.sh aus und starte die Spielwiese neu.',

  Inbox: 'Posteingang',
  'Empty the inbox': 'Posteingang leeren',
  'Mails and messages from BeamServ-UI arrive here.': 'Hier landen Mails und Nachrichten von BeamServ-UI.',
  From: 'Von',
  To: 'An',
  'What was sent': 'Was gesendet wurde',

  'Wrong setup code is refused': 'Falscher Code wird abgelehnt',
  'New server: goes through and starts': 'Neuer Server: läuft durch und startet',
  'Pterodactyl: key, server and folder are found':
    'Pterodactyl: Schlüssel, Server und Ordner werden gefunden',
  'Pterodactyl: a wrong key is explained': 'Pterodactyl: ein falscher Schlüssel wird erklärt',
  'Sign in with panel accounts works for boss and helper, but not for stranger':
    'Anmelden mit Panel-Konten klappt für boss und helper, aber nicht für stranger',
  'Choose another language right at the start': 'Gleich am Anfang eine andere Sprache wählen',
  'Sign-in': 'Anmeldung',
  'The needle moves calmly, also when you leave the window':
    'Die Nadel bewegt sich ruhig, auch wenn du das Fenster verlässt',
  'Without "Stay signed in" you are signed out after closing the browser':
    'Ohne "Angemeldet bleiben" bist du nach dem Schließen des Browsers abgemeldet',
  'The profile lists your devices, and you can sign out a single one':
    'Das Profil zeigt deine Geräte, und du kannst ein einzelnes abmelden',
  'Account friend sees only what it may': 'Konto friend sieht nur, was es darf',
  'Wrong passwords lock the account for a while': 'Falsche Passwörter sperren das Konto eine Weile',
  'Servers and players': 'Server und Spieler',
  'Start, stop and restart': 'Starten, stoppen und neu starten',
  'Switch between the servers at the top': 'Oben zwischen den Servern wechseln',
  'Kick, ban, mute and whitelist': 'Kicken, bannen, stummschalten und Whitelist',
  'With the whitelist on, strangers do not get in': 'Mit Whitelist kommt kein Fremder rein',
  'Weather, time and rules': 'Wetter, Uhrzeit und Regeln',
  'After a crash the server comes back by itself': 'Nach einem Absturz kommt der Server von selbst wieder',
  Mods: 'Mods',
  'Upload a mod, also several at once': 'Einen Mod hochladen, auch mehrere auf einmal',
  'Unpack an archive with several mods': 'Archiv mit mehreren Mods wird entpackt',
  'A broken archive is refused with a reason': 'Ein kaputtes Archiv wird mit Grund abgelehnt',
  'Download, delete and restore': 'Herunterladen, löschen und wiederherstellen',
  'Mods from the cloud arrive by themselves': 'Mods aus der Cloud kommen von selbst an',
  'Connect every kind of cloud once': 'Jede Art von Cloud einmal verbinden',
  'The cloud is away and comes back': 'Die Cloud ist weg und kommt wieder',
  'Send a test with every kind': 'Mit jeder Art einen Test senden',
  'Wrong password of the mail server is explained': 'Falsches Passwort vom Mailserver wird erklärt',
  'Stop a server for a minute: it is reported, also when it is back':
    'Einen Server für eine Minute stoppen: Es kommt eine Meldung, auch wenn er wieder da ist',
  'Messages in another language': 'Nachrichten in einer anderen Sprache',
  'Apps and updates': 'Apps und Updates',
  'Windows: install and uninstall': 'Windows: installieren und wieder entfernen',
  'Windows: move the window at the top, maximize, close':
    'Windows: Fenster oben anfassen und verschieben, maximieren, schließen',
  'Windows: connect, download a mod, close': 'Windows: verbinden, Mod herunterladen, schließen',
  'Windows: run servers on this computer': 'Windows: Server auf diesem PC betreiben',
  'Linux: the same': 'Linux: das Gleiche',
  'Android: connect, upload a mod, back button, download':
    'Android: verbinden, Mod hochladen, Zurück-Taste, Download',
  'Install the update to 99.0.0': 'Das Update auf 99.0.0 installieren',
  'Automatic update while nobody is playing': 'Automatisches Update, während niemand spielt',
};
