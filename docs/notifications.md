# Meldungen an Proxmox

Der Dienst kann Proxmox etwas melden, zum Beispiel dass ein Lüfter steht. Er benutzt dazu keinen eigenen Weg in Proxmox hinein, sondern den, den Proxmox für lokale Dienste vorsieht: eine Mail an `root` über `sendmail` (Postfix). Proxmox macht daraus eine Benachrichtigung vom Typ `system-mail` und gibt sie an die Matcher und Ziele weiter, die du unter Benachrichtigungen eingerichtet hast (Mail, Gotify, Webhook).

## Was gesendet wird

Einstellungen, Karte „Meldungen an Proxmox“ (aus, bis du sie einschaltest):

| Ereignis | Wann | Wie oft |
|---|---|---|
| Lüfter steht | ein angesteuerter Lüfter meldet 0 U/min (der Regler hat ihn an die Automatik des Chips zurückgegeben) | einmal beim Eintreten, höchstens alle 10 Minuten |
| Notfall-Grenze erreicht | die Lüfter laufen mit voller Drehzahl, weil die CPU oder eine Platte die Grenze erreicht hat oder die CPU-Temperatur nicht lesbar ist | wie oben |

„Testnachricht senden“ schickt eine Mail, auch bei ausgeschalteten Ereignissen. Der Betreff beginnt immer mit `UGREEN NAS Control:`; daran kann ein Matcher in Proxmox die Meldungen herausgreifen (Feld `type` = `system-mail`, Betreff enthält den Text).

## Voraussetzungen

- `sendmail` ist da (auf Proxmox kommt es von Postfix) und Postfix kann zustellen. Für die Zustellung nach außen braucht Postfix meist ein Relay, oder du nimmst ein Ziel, das ohne Mail auskommt (Gotify, Webhook).
- Der Dienst läuft in einer Sandbox; die Unit erlaubt ihm das Schreiben in `/var/spool/postfix`, damit `sendmail` die Mail in die Warteschlange legen kann.
- Der Dienst sieht nur, ob `sendmail` die Mail angenommen hat, nicht ob sie ankommt. Bei einem Fehler steht die Meldung von `sendmail` im Journal (`journalctl -u ugreen-nas-control-proxmox`).

## Nicht bestätigt

Auf einem Gerät ist der Weg noch nicht geprüft: Kommt die Testnachricht beim Ziel an, und greift ein Matcher auf `system-mail`? In einem Forumsbeitrag wird berichtet, dass `system-mail`-Benachrichtigungen bei einem Nutzer nicht ankamen. Bis zum Test ist das hier eine Annahme nach der Proxmox-Dokumentation ([Notifications](https://pbs.proxmox.com/docs/notifications.html)).
