# Player-independent live radio reports

`!radio` can read a short-lived station report from your player. `!np`
continues to read ListenBrainz and display regular tracks only; it does not
read or publish these reports. Players need a source of live playback state.
They can use the same report format without adding new commands or changing GoBot.

## Feishin on a separate computer

1. On the GoBot host and on the computer running Feishin, build
   `bin/radio-reporter` with `make radio-reporter` from the same GoBot revision.
2. Use Feishin desktop v1.17 or compatible, and its **Settings → Remote**
   server with a username and password. Feishin's server can listen on LAN
   interfaces; don't enable it on an untrusted network, port-forward it, or
   make it public. Restrict inbound access to the application before enabling
   Remote. The reporter connects only to `127.0.0.1` on the same computer.
3. Set `FEISHIN_REMOTE_USERNAME` and `FEISHIN_REMOTE_PASSWORD` in the local
   reporter's environment using a local secret store or a private shell prompt.
   Don't put the credentials in your shell history, GoBot configuration, or IRC.
   This checks one snapshot locally:

   ~~~sh
   ./bin/radio-reporter feishin --port 4333 --once
   ~~~

4. Start reporting over an existing authorized SSH connection. Replace the
   example SSH destination, installation directory, IRC network, and account:

   ~~~sh
   ./bin/radio-reporter feishin --port 4333 |
     ssh -T bot-operator@bot-host 'cd /opt/gobot && ./bin/radio-reporter receive --network example-net --account music_fan'
   ~~~

5. While the reporter is running, start a station in Feishin. Run `!radio`
   without arguments from the matching **authenticated** IRC account, then
   pause the station and check again. `!radio <username>` still performs a
   one-off public ListenBrainz lookup instead of reading a private report.

Feishin's Remote status includes the station name and a playback state but
does not include the radio song title or artist. GoBot shows the actual
station without reusing a track from Feishin's normal play queue. The adapter
refreshes every five seconds; a disconnected reporter stops refreshing the
snapshot, which expires after 20 seconds.

## Connect another player

An adapter can send one JSON object per line into the same `receive` command:

~~~json
{"playing":true,"station":"Example Jazz FM","title":"Example Track","artist":"Example Artist"}
{"playing":false}
~~~

The station name is required when playing; the title and artist are optional.
Publish on changes and refresh the current state at least every ten seconds.
Send the stopped state on pause or stop. Do not reuse a station from the last
session or send URLs, credentials, account names, or timestamps in the report.

The SSH receiver assigns the report to the exact network and IRC account in
its command; the player cannot select a different account in the payload.
Only an operator or a trusted, restricted publisher should have write access.
Don't grant general SSH access just to allow reporting. GoBot receives only
station metadata, not the feed, queue, or commands to control Feishin.

Reports live in a private directory (`data/radio-presence` by default). If
you set `plugins.radio.presence_dir`, also pass that directory to `receive --dir`.
Both commands need access as the same operating-system user, and the directory
must not allow group or public access. An empty `presence_dir` disables the
local reporter.
