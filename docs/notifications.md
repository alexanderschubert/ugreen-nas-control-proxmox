# Meldungen an Proxmox

Der Dienst kann Proxmox etwas melden, zum Beispiel dass ein Lüfter steht. Er benutzt dazu keinen eigenen Weg in Proxmox hinein, sondern den, den Proxmox für lokale Dienste vorsieht: eine Mail an `root` über `sendmail` (Postfix). Proxmox macht daraus eine Benachrichtigung vom Typ `system-mail` und gibt sie an die Matcher und Ziele weiter, die du unter Benachrichtigungen eingerichtet hast (Mail, Gotify, Webhook).

## Was gesendet wird

Einstellungen, Karte „Meldungen an Proxmox“ (aus, bis du sie einschaltest):

| Ereignis | Wann | Wie oft |
|---|---|---|
| Lüfter steht | ein angesteuerter Lüfter meldet 0 U/min (der Regler hat ihn an die Automatik des Chips zurückgegeben) | einmal beim Eintreten, höchstens alle 10 Minuten |
| Notfall-Grenze erreicht | die Lüfter laufen mit voller Drehzahl, weil die CPU oder eine Platte die Grenze erreicht hat oder die CPU-Temperatur nicht lesbar ist | wie oben |

Der Schalter „Proxmox-Benachrichtigung senden“ auf der Seite Sicherheit (Karte „Lüfter steht“) ist dieselbe Einstellung wie „Wenn ein Lüfter steht“: er schaltet bei Bedarf die Meldungen ein und speichert sofort. Ein Lüfter gilt als stehend nach 16 Sekunden mit 0 U/min.

„Testnachricht senden“ schickt eine Mail, auch bei ausgeschalteten Ereignissen. Der Betreff beginnt immer mit `UGREEN NAS Control:`; daran kann ein Matcher in Proxmox die Meldungen herausgreifen (Feld `type` = `system-mail`, Betreff enthält den Text).

## Voraussetzungen

- `sendmail` ist da (auf Proxmox kommt es von Postfix) und Postfix kann zustellen. Für die Zustellung nach außen braucht Postfix meist ein Relay, oder du nimmst ein Ziel, das ohne Mail auskommt (Gotify, Webhook).
- Der Dienst läuft in einer Sandbox; die Unit erlaubt ihm das Schreiben in `/var/spool/postfix`, damit `sendmail` die Mail in die Warteschlange legen kann.
- Der Dienst sieht nur, ob `sendmail` die Mail angenommen hat, nicht ob sie ankommt. Bei einem Fehler steht die Meldung von `sendmail` im Journal (`journalctl -u ugreen-nas-control-proxmox`).

## Bestätigt und nicht bestätigt

Bestätigt auf dem DXP2800 (PBS 4.2.15, Testkanal 1.1.1+next.30): Die Testnachricht geht über `sendmail` und Postfix an `proxmox-mail-forward` (Journal: „submitted notification … to notification queue“) und kommt über einen Matcher mit `type` = `system-mail` bei einem Gotify-Ziel an. Wichtig: Im Matcher muss das Ziel wirklich **angehakt** sein, sonst läuft die Meldung nur über den Standard-Matcher an „mail-to-root“.

Der Standard-Matcher schickt jede Benachrichtigung zusätzlich an „mail-to-root“. Kann Postfix nicht nach außen zustellen (zum Beispiel weil die IP gesperrt ist), bleibt diese Mail in der Warteschlange (`mailq`) und wird immer wieder versucht; das betrifft alle Proxmox-Meldungen, nicht nur unsere.

Nicht bestätigt: die echten Ereignisse („Lüfter steht“, „Notfall-Grenze erreicht“) auf dem Gerät, und PVE.

Fehler beim Test und ihre Ursachen:

- `getifaddrs: Address family not supported by protocol`: die Unit erlaubte keine Netlink-Sockets (behoben mit `AF_NETLINK` in `RestrictAddressFamilies`, ab 1.1.1+next.30).
- Die Meldung „Die Mail an root wurde an Postfix übergeben“ heißt nur, dass `sendmail` sie angenommen hat; wo sie danach bleibt, zeigt `journalctl -u postfix` und `mailq`.
