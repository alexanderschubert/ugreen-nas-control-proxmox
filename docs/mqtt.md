# MQTT

Der Dienst kann den Zustand des NAS an einen MQTT-Broker schicken, für Anzeigen und Home Assistant. Er liest nur: nichts davon schreibt an die Hardware, und der Dienst nimmt keine Befehle an. Standardmäßig **aus**.
Der MQTT-Client stammt aus dem Unraid-Plugin (MIT, `backend/internal/mqtt/client.go`), der Rest ist neu.

## Einschalten

Seite „Einstellungen“, Karte „MQTT“: Schalter, Broker (Name oder Adresse), Port (Standard 1883, bei TLS meist 8883), Benutzer, Passwort, Name in den Themen (leer: der Rechnername) und der Abstand zwischen zwei Zuständen (2 bis 60 Sekunden, Standard 5).
Ein Speichern wirkt innerhalb einer Sekunde, ohne Neustart des Dienstes. Die Karte zeigt, was der Veröffentlicher tut (Aus, Verbindet, Verbunden, Nicht verbunden mit dem Grund), und „Verbindung testen“ verbindet einmal mit den Werten der Karte, gespeichert oder nicht.
Der Test hat eine eigene Client-Kennung (`…-test`), die laufende Verbindung bleibt also bestehen.

Das Passwort steht nur in `/etc/ugreen-nas-control/config.json` (Rechte `0600`). Die Seite bekommt es nie zurück, auch nicht in `/api/status`; sie weiß nur, dass eines gespeichert ist (`pass_set`). Ein Speichern ohne Passwort behält das gespeicherte, ein neues ersetzt es. Beim Test ohne eingetipptes Passwort wird das gespeicherte benutzt.

## Themen

Unterhalb von `ugreen-nas/<Name>/`, die Inhalte sind JSON:

| Thema | Richtung | Inhalt |
|---|---|---|
| `state` | aus | Zeit, Modell, Produkt (`pbs` oder `pve`), Version, Laufzeit, Lüftermodus, ob der Dienst den Lüfter regelt, CPU-Temperatur und Platine (immer °C), Lüfter (Name, U/min, Prozent), Schächte (Platte, Größe, Temperatur, Standby, SMART `warn`/`fail`, ZFS `scrub`/`resilver`/`fault`), SSDs, Netzwerk (Link, Geschwindigkeit), Aufträge (läuft, fehlgeschlagen) und Warnungen |
| `availability` | aus | `online` oder `offline` (letzter Wille des Clients, aufbewahrt) |

Warnungen (`alarms`) haben einen `code` für die Übersetzung in einer Anzeige: `cpu_hot` (ab der CPU-Grenze der Lüfter), `cpu_unreadable`, `disk_hot` (heißeste Platte ab der Platten-Grenze) und `nvme_hot` (ab 75 °C). Sie erscheinen auch, wenn der Dienst die Lüfter nicht regelt.
Die Zustände der Schächte und die Aufträge sind dieselben wie bei den LEDs ([leds.md](leds.md#zustände-von-proxmox)).

## Verbindung

MQTT 3.1.1, saubere Sitzung, Keep-Alive 30 s, Wiederverbindung nach 1 s, bis zu alle 60 s. TLS (ab 1.2) prüft das Zertifikat des Brokers und seinen Namen gegen die CA-Zertifikate des Rechners; ein Zertifikat einer eigenen oder selbst signierten CA wird abgelehnt, eine Einstellung dafür gibt es nicht.
Eine abgelehnte Verbindung steht mit dem Grund des Brokers im Journal (`journalctl -u ugreen-nas-control-proxmox`) und auf der Karte. Ein Paket, das ein Broker nicht schicken darf, beendet die Verbindung, danach wird neu verbunden.

## Noch nicht auf Hardware oder einem Broker belegt

- Gegen **Mosquitto 2.0.18** mit Benutzer und Passwort ist es gelaufen: Verbindungstest, abgelehntes falsches Passwort, `availability` online, `state` im Abstand, `offline` beim Beenden. Mit Home Assistant, TLS und einem Broker im Netz ist es nicht gelaufen. Die Tests prüfen außerdem mit einem kleinen Broker das Wiederverbinden bei geänderten Einstellungen und die abgelehnte Anmeldung.
- Den Lauf gegen einen eigenen Broker macht `MQTT_TEST_PORT=1883 MQTT_TEST_USER=… MQTT_TEST_PASS=… go test -run RealBroker -v ./internal/mqtt` (ohne `MQTT_TEST_PORT` wird er übersprungen).
- Es fehlen gegenüber dem Plugin: die Befehle über `cmd` (Neustart, Herunterfahren), Netzwerkraten und Adressen, Speicherplatz der Pools, laufende Paritätsprüfung, Meldungen und Updates (Unraid-Teile entfallen). Home-Assistant-Erkennung (Discovery) gibt es auch im Plugin nicht.
