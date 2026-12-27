# Plugins and commands

Plugins are enabled or disabled under plugins.<name>.enabled in config.yaml.
!help prints a compact one-line index; use !help <plugin> for details.
!alias prints aliases without flooding the channel.

## Plugin index

- correction: IRC-style spelling corrections
- banter: optional replies when GoBot is directly addressed
- welcome: optional, probability-based join greetings with a per-channel cooldown
- urltitle: page titles and YouTube metadata
- youtube: single-result YouTube video and music search
- cve: NVD CVE lookup with CVSS and affected software
- ipinfo: IP/ASN context through IP-API
- acronym: local operator-maintained acronym expansion
- weather: Open-Meteo weather, no key required
- steam: Steam game search, genre links, and most-played lookup, no key required
- imdb: keyless IMDb movie and film title search
- lyrics: Genius song and lyrics-page search
- news: NewsAPI headlines and search
- ask: DuckDuckGo Search Assist with bounded public-result excerpts, Instant Answer, and Wikidata fallbacks
- wikipedia: English Wikipedia summaries
- horoscope: daily zodiac horoscopes
- urban: Urban Dictionary definitions
- reddit: compact Reddit post metadata
- foods: local food, cuisine, beer, coffee, tea, and wine suggestions
- sports: broad local sports suggestions
- car: broad local make, model, and production-span suggestions
- define: short English dictionary definitions
- calc: safe local arithmetic and unit conversion
- github: compact public GitHub repository, issue, release, user, commit, and search lookups
- grab: save, replay, search, and randomly show memorable channel lines
- note: private per-account notes with bounded persistence and expiry
- linux: current Linux kernel release lines from kernel.org
- weapons: high-level local firearm and weapons-name catalog
- paste: create bounded pastes through a configured Opengist instance
- crypto: local hashes, Base64, and URL encoding utilities
- pkg: Go, npm, and PyPI package metadata lookups
- port: local bidirectional well-known port/service lookup
- audit: package vulnerability discovery through OSV
- docker: Docker Hub image metadata lookup
- status: public website HTTP status/response time, or local bot connection, uptime, and counters
- xkcd: latest or numbered XKCD comics
- listenbrainz: current or recently played ListenBrainz tracks (keyless)
- radio: personal live radio via ListenBrainz, plus the direct Lounge24 feed (keyless)
- cats: short cat facts
- eightball: customizable Magic 8-Ball answers
- doobie: 3-2-1 smoke countdown with `!doobie`, `!420`, `$doobie`, or `$420`
- fun: local yo-momma jokes, one-liners, puns, and wisdom
- attack: playful target-based actions and messages
- luv: persistent blue-heart points for spreading kindness
- scramble: local first-correct-answer word game
- puzzle: timed local numbers, trivia, word, logic, anagram, and crossword puzzles
- cheer: family-friendly cheers
- seen, tell, karma, and dice: channel utilities
- quote, choose, and time: lightweight utilities
- channelstats: persistent per-channel statistics
- help and alias: command discovery
- blackjack, pool, poll, remind, and duckhunt: games and activities
- bday: persistent birthdays with optional daily announcements
- coinflip, rps, and slots: secure-random casual games
- dadjoke: dad jokes with a bundled offline fallback
- trivia: timed channel trivia with persistent scores
- wordle: deterministic daily channel Wordle puzzles

Most command responses are rate-limited. See
[Configuration](configuration.md#rate-limits-and-join-warmup).

Every command in the six plugins below emits exactly one bounded IRC line per
invocation. Third-party text is sanitized, and summaries use truncation or a
`+ N more` suffix rather than sending additional lines.

## Birthday tracker

~~~text
!bday set 04-23
!bday
!bday Alice
!bday list
!bday next
!bday delete
!birthday
~~~

Birthdays are stored by authenticated IRC account when available, falling back
to the network and nickname. Dates are month/day only and strictly validated.
The optional daily announcement runs at the configured UTC hour and remembers
announced nicknames in memory until the process restarts.

~~~yaml
plugins:
  bday:
    enabled: true
    announce: true
    announce_hour: 9
~~~

## Coin flip, RPS, and slots

~~~text
!coinflip [nick]
!rps rock
!rps stats
!rps leaderboard
!slots
~~~

Coin flips, RPS throws, and slot reels use the operating system cryptographic
random source. RPS records are scoped to network/channel/account in BoltDB;
slots have weighted reels but no currency or wagering. The plugins keep their
own channel or user cooldowns in addition to GoBot's global command limit.

~~~yaml
plugins:
  coinflip: {enabled: true, cooldown_seconds: 3}
  rps: {enabled: true, cooldown_seconds: 5, max_length: 300}
  slots: {enabled: true, cooldown_seconds: 8, max_length: 300}
~~~

## Dad jokes

`!dadjoke`, `!dad`, and `!punchline` fetch a short JSON dad joke over HTTPS.
Transient failures use a bundled fallback bank, so the command still returns a
single bounded response when the service is unavailable.

~~~yaml
plugins:
  dadjoke:
    enabled: true
    timeout_seconds: 8
    cooldown_seconds: 10
    max_length: 360
~~~

## Trivia

~~~text
!trivia
A
!trivia score
!trivia leaderboard
!trivia stop
~~~

Trivia accepts bare A/B/C/D answers or `!answer A`, allows one active question
per channel, and stores correct-answer totals by channel and account. Questions
come from Open Trivia Database when available; an offline ten-question fallback
keeps the command usable during network failures. `!t` and `!tq` are short
aliases; GoBot keeps the existing `!q` and `!question` ask commands unchanged.
Stopping an active question requires an authenticated account listed in
`owner_accounts`.

~~~yaml
plugins:
  trivia:
    enabled: true
    answer_seconds: 30
    cooldown_seconds: 5
    timeout_seconds: 10
    max_length: 400
    fallback_questions_file: ""
~~~

## Wordle

~~~text
!wordle
!guess crane
!wordle hint
!wordle give up
!wordle stats
~~~

Wordle selects one stable answer per UTC date and channel by hashing the date
and channel name with SHA-256. Guesses, hints, and all-time wins/losses survive
restarts in BoltDB. The checked-in `data/wordle/words.txt` catalog contains
common five-letter words and is used for both answers and guess validation.

~~~yaml
plugins:
  wordle:
    enabled: true
    words_file: "data/wordle/words.txt"
    max_guesses: 6
    max_length: 400
~~~

## Paste

`!paste <text>` creates a paste through an Opengist-compatible server. If the
argument is an HTTP or HTTPS URL, GoBot fetches a bounded amount of its content
before creating the paste. Configure the server and token out of band:

~~~yaml
plugins:
  paste:
    enabled: true
    provider: opengist
    base_url: "https://paste.example.net"
    default_visibility: unlisted
    max_input_length: 4096
~~~

Set `BOT_PASTE_BASE_URL` and `BOT_PASTE_TOKEN` in `.env` or the service
environment. The token is never read from `config.yaml`; oversized input is
truncated and reported in the single response line. URL fetching is an
outbound request made from the bot host, disables proxies, rejects private and
local targets, and follows only redirects that resolve to public HTTP(S)
addresses. Keep normal host egress controls in place because URL pasting is
still an outbound network capability. To insert real line breaks into inline IRC text, enable
`hard_wrap` and choose a `hard_wrap_width` (80 by default). URL-fetched content
is left unchanged unless `hard_wrap_urls: true` is also configured; softwrap in
the Opengist editor remains a display preference and does not change file
content.

## Crypto and encoding

The `crypto` plugin performs local-only operations with the Go standard
library:

~~~text
!hash sha256 hello
!md5 hello
!sha1 hello
!sha256 hello
!sha512 hello
!b64encode hello world
!b64decode aGVsbG8=
!urlencode hello world
!urldecode hello+world
~~~

Input is capped at 512 characters and results are sanitized before being sent
to IRC. Invalid input returns one error line. These commands make no network
requests. MD5 and SHA-1 are provided for compatibility and checksums only; do
not use them for password storage, signatures, or other security decisions.

## Package metadata

Use `!pkg go`, `!pkg npm`, or `!pkg pip` for current registry metadata, with an
optional version for a specific release. `!package` is an alias. The plugin
uses the public Go module proxy, npm registry, and PyPI endpoints, requires no
API keys, and bounds both request time and response length. The Go module proxy
response is handled using its canonical `Version` field, so paths such as
`gopkg.in/irc.v3` work correctly.

Examples:

~~~text
!pkg go github.com/variablenix/GoBot
!pkg npm lodash
!pkg pip requests 2.32.3
!pkg go irc
~~~

Responses include the registry version, a sanitized description when present,
and the canonical package page. If an exact name is not found, GoBot performs a
bounded best-effort search and returns possible Go, npm, or PyPI matches with
links; use the suggested full name for metadata. `!package` is the only alias.

## Ports

`!port 443` looks up a port number and `!port ssh` looks up a service name.
`!ports` is an alias. The catalog is local and can be maintained in
`data/ports.txt`; it does not make network requests. The catalog includes every
port from 0 through 1023 plus common higher-numbered services. Output is
bounded to one line and the plugin has no configurable `max_length`.

## Vulnerability audit

`!audit <go|npm|pip> <package> [version]` queries OSV for known package
vulnerabilities. `!vuln` and `!osv` are aliases. Without a version, GoBot also
checks the package's current registry version and reports whether that latest
version is affected. Set `max_vulns_shown` to control the number of CVEs shown
in the one-line summary; `timeout_seconds` and `max_length` also apply. No API
key is required. With no version, the request omits the OSV `version` field,
then fetches the latest registry version and evaluates OSV affected ranges.
With a version, it performs an exact OSV query. Severity comes from OSV's
database-specific or severity fields, and fixed versions are shown when OSV
provides them. If the package cannot be resolved exactly, GoBot returns a
bounded list of possible Go, npm, or PyPI package names; it does not audit all
fuzzy matches automatically.

## Docker Hub

`!docker nginx` looks up an official Docker Hub image, while
`!docker traefik/traefik` looks up a user or organization image. `!hub` and
`!dockerhub` are aliases. The plugin uses Docker Hub's public repository and
tag APIs, formats pull counts compactly, and keeps the response to one IRC
line. An image without a slash uses Docker Hub's `library` namespace and links
to `hub.docker.com/_/<image>`; an image containing one slash is treated as a
user or organization image and links to `hub.docker.com/r/<user>/<image>`.

The full `!help` menu is kept short in channels. If it would exceed one
message, GoBot sends the complete menu to the requesting user's PM and posts a
brief notice in the channel. Plugin-specific help uses the same behavior.

## Talking to GoBot

With banter enabled, address the bot in a channel:

~~~text
GoBot hello, how are you?
@GoBot hello
~~~

Banter is intentionally random and will not respond to every message. Commands
can be sent in a channel or by direct message where supported:

~~~text
!help
!weather Seattle
!quote
!tell username hello
~~~

!tell queues a message for the next time the addressed nickname speaks:

~~~text
!tell GoBot you are awesome
~~~

GoBot confirms that it will tell GoBot the next time they speak. When GoBot
next sends a message, the pending message is delivered in that channel or
conversation. Pending messages are stored in BoltDB and survive restarts.

If the addressed nickname is GoBot's own configured nickname, it replies with
a short humorous message instead of queueing a message for itself. A queued
tell is delivered when that nickname next sends either a channel message or a
private message to GoBot.

## Personal notes

The `note` plugin stores small, user-invoked notes by authenticated IRC account:

~~~text
!note add vegas https://example.com
!note vegas
!note list
!note delete vegas
!note clear
~~~

`!notes` is an alias for `!note`. Send all note commands in a private message
to GoBot while identified to an IRC account. The network must provide account
tags; unverified nicknames cannot read or modify notes. Channel commands only
receive a private usage notice and do not read, write, or expose notes.
Records are scoped to both network and account, so a same-named account on
another network cannot claim them. Legacy unscoped/nickname records remain in
the old `notes` bucket, untouched and inaccessible to commands; new records use
`notes_v2`. An operator must verify legacy ownership before any offline recovery;
there is deliberately no automatic ownership claim or destructive migration.
Notes are limited
to 50 per user by default, with 400 characters per note, and unused notes expire
after 180 days. Operators can change these limits with `plugins.note.max_notes`,
`plugins.note.max_note_length`, and `plugins.note.expiry_days`; set
`expiry_days: 0` to disable expiry.

User-controlled HTTP fetchers (`urltitle`, paste-source fetches, Ask excerpts,
and website status checks) share a strict public-IP policy. Shared/CGNAT,
benchmark, documentation, reserved, local, and transition addresses are not
valid targets. Redirects and response headers are bounded, proxies cannot
bypass destination validation, and URL previews use at most four background
workers across networks. URL-preview logs omit query strings and paths.

## Join greetings

The optional `welcome` plugin posts a short, playful line when another user
joins a channel. It is disabled by default. Enable it in `config.yaml`:

~~~yaml
plugins:
  welcome:
    enabled: true
    probability: 0.15
    cooldown_seconds: 120
    messages_file: "data/welcome.txt"
~~~

`probability` is the chance that an individual join produces a greeting. The
cooldown is tracked separately for each channel, so a busy channel cannot be
flooded by a greeting for every arrival. The catalog contains short original
lines and supports the `{nick}` placeholder:

~~~text
The Evil Has Landed.
A wild Pzycho appeared!
~~~

There is no command to enable it at runtime. Once enabled, it applies to
channels where GoBot is present. The bot's own join is ignored, and the normal
post-join warmup also suppresses replayed events during startup.

## Correction

Use familiar IRC correction syntax immediately after the message to correct:

~~~text
I need a wiiifee
s/wiiifee/wife/
~~~

Add /g for every matching occurrence:

~~~text
s/wiiifee/wife/g
~~~

The correction history is kept in memory and controlled by history_size.

## URL titles

When someone posts an HTTP or HTTPS URL, GoBot fetches a title. It prefers Open
Graph and Twitter metadata, then falls back to the HTML title element.
YouTube links are formatted with title, channel, and duration when available:

~~~text
[YouTube] Video title | Channel: Example Channel | 1m 37s
~~~

An optional YouTube Data API v3 key gives the most reliable title, channel, and
duration data. Without it, GoBot uses public oEmbed, player metadata, and HTML
fallbacks; restricted or dynamically rendered videos may not expose duration.
Sites that block automated requests may not provide a title. Access-denied and
error titles are suppressed rather than posted.

Keep the key out of Git:

~~~env
BOT_YOUTUBE_API_KEY=your-youtube-data-api-key
~~~

The key needs YouTube Data API v3 enabled. GoBot requests only snippet and
contentDetails for the linked video.

## YouTube search

Search YouTube for one regular video or music video and receive a concise
short link:

~~~text
!yt SMOKE WEED EVERYDAY
!youtube Linux server setup
~~~

The response is labeled `[YouTube]`, includes the title, channel when available,
and a `https://youtu.be/...` link. When `BOT_YOUTUBE_API_KEY` is configured, GoBot
also adds the video's public view and like totals when YouTube exposes them.
The same yellow `👁` views and green `👍` likes formatting is used for API,
public-page, and indexed fallback results, including age-confirmation searches.
The statistics are best-effort: a missing like count, an API limitation, or a
temporary statistics lookup failure does not prevent the search result from
being returned. This lookup is limited to one second within the command's
overall timeout; unavailable counts are omitted rather than invented.
The command searches video results, which includes music
videos and other YouTube video content. GoBot uses the key for the official
Data API search and statistics lookup, then falls back to YouTube's public
results page when the key is unavailable or the API cannot be used. If that
page provides no usable video results (including consent or age-confirmation
pages), a public web search restricted to YouTube watch links supplies an
indexed video title and short link. Only validated YouTube video URLs are
accepted; optional oEmbed metadata adds the channel when available. GoBot
also retries the explicit title portion of `artist - title` searches when the
full indexed query has no usable match (for example, a misspelled artist).
This does not bypass sign-in or age restrictions for viewing a video. Each earlier
provider has a bounded time budget so it cannot consume the entire fallback
deadline. Titles, bylines, and statistics are shortened or omitted as needed
to preserve the video link and IRC byte limit, including Unicode replies.
Configure `plugins.youtube.max_length` and `plugins.youtube.timeout_seconds` as needed.
The API key is optional, but improves search reliability and avoids depending
on changes to YouTube's public results HTML.

## CVE lookup

The `cve` plugin queries the NVD's public CVE 2.0 API and requires no API key:

~~~text
!cve CVE-2024-3094
!vuln CVE-2024-3094
~~~

The shared `!vuln` alias routes CVE identifiers here and package queries such as
`!vuln npm lodash` to the package-audit plugin when that plugin is enabled.

GoBot returns the CVE ID, the best available CVSS score and severity, up to
three affected vendor/product/version labels, and the NVD detail link. NVD
records may not have a score yet, and CPE applicability data can be broad, so
the response omits fields that are unavailable. The lookup accepts only a
single CVE identifier and never fetches a user-supplied URL. For keyword or
broader searches, use the [NVD CVE search page](https://nvd.nist.gov/vuln/search).

~~~yaml
plugins:
  cve:
    enabled: true
    timeout_seconds: 8
    max_length: 360
~~~

## IP and ASN context

Use `!ip` or `!asn` with an IP address or hostname:

~~~text
!ip 8.8.8.8
!asn 1.1.1.1
!ip resolver.example.net
~~~

The response includes the resolved address, ASN, organization, country,
datacenter/hosting and proxy/VPN/Tor indicators, plus reverse DNS when the
provider supplies it. GoBot uses IP-API's free keyless JSON endpoint and
spaces requests to respect its public rate limit. The free endpoint is HTTP,
so do not use this command for sensitive private data; the lookup target is
sent to IP-API. Hostnames are passed to IP-API for resolution, but arbitrary
URLs, paths, and line breaks are rejected. `!asn` is an output alias for an
address lookup; it does not accept a bare ASN number as a separate BGP query.

~~~yaml
plugins:
  ipinfo:
    enabled: true
    timeout_seconds: 8
    max_length: 320
~~~

## Acronyms

`acronym` is a local, offline text-file expander for common business, medical,
education, government, science, internet/chat, finance, and technology terms:

~~~text
!acronym MTTR
!acro rDNS
!acronym API
!acronym API technology
!acronym htpp
~~~

Entries use `ACRONYM|expansion[|context]` per line. Blank lines and `#` comments
are ignored, matching is case-insensitive, and malformed entries are skipped.
The first entry for an acronym is the common/default meaning; additional
meanings can be selected with a context, such as `!acronym API medical`.
Multi-word keys such as `PCI DSS` are supported. If an exact lookup fails,
GoBot performs a bounded local fuzzy check and returns at most one suggestion,
for example: `[acronym] no exact match for htpp; did you mean HTTP?` It does
not silently substitute the suggestion or make a network request.

The bundled catalog is intentionally local, versioned, fast, and deterministic.
Operators can edit or replace `data/acronyms.txt` to add organization-specific
jargon without an API key or runtime dependency. Its broad common-term catalog
was researched offline using public references including the [Section508
acronym list](https://www.section508.gov/tools/acronyms-abbreviations/), NIST
CSRC, IETF RFCs, and the CNCF Cloud Native Glossary.

~~~yaml
plugins:
  acronym:
    enabled: true
    data_file: "data/acronyms.txt"
    max_length: 320
~~~

## Word scramble

Start a local channel round with:

~~~text
!scramble
!scramble status
~~~

GoBot chooses a local word, scrambles it, and awards the first exact answer in
that channel one persisted karma point. A round expires after five minutes;
`!scramble status` shows the active scramble without revealing the answer.
The word list is local and editable, and the winning karma plus a separate
scramble win record are stored in BoltDB. The bundled list focuses on computing,
networking, security, and operations vocabulary. No external API or answer text
is sent anywhere.

~~~yaml
plugins:
  scramble:
    enabled: true
    data_file: "data/scramble.txt"
    timeout_minutes: 5
    max_length: 240
~~~

## Puzzle games

Start a timed puzzle round in the current channel:

~~~text
!puzzle numbers
!puzzle trivia
!puzzle word
!puzzle logic
!puzzle anagram
!puzzle crossword
!puzzle random
!puzzles
!puzzle status
!puzzle stop
~~~

`numbers` generates a target and six numbers. Players submit arithmetic
expressions as ordinary channel messages, using only the supplied numbers at
most once and the operators `+`, `-`, `*`, `/`, and parentheses. Division may
produce a fraction; answers are compared exactly, so the closest result wins.
An exact answer ends the round immediately.

The other categories use local, operator-maintained catalogs:

- `trivia`: general knowledge questions
- `word`: synonym and antonym prompts
- `logic`: riddles and sequence questions
- `anagram`: unscramble a word from the configured scramble catalog
- `crossword`: short crossword-style clues
- `random`: rotates through all available categories before repeating one

Text answers are normalized for case, punctuation, and spacing. The first
correct answer wins. Invalid or unrelated channel messages are ignored, and
every response is one bounded IRC line. Catalog entries use
`prompt|answer[|alternate;answers]`, with one entry per line. The default files
are `data/puzzles/trivia.txt`, `word.txt`, `logic.txt`, and `crossword.txt`.
Within a channel, clues and anagrams are not repeated until their available
catalog has been used, then that pool starts a new cycle.

The default round lasts 45 seconds and is tracked separately per network and
channel. Active rounds are held in memory and disappear if GoBot restarts; no
network calls or external game data are required.

Optional settings:

~~~yaml
plugins:
  puzzle:
    enabled: true
    timeout_seconds: 45
    max_length: 360
    data_dir: "data/puzzles"
    anagram_file: "data/scramble.txt"
~~~

## Weather

Weather uses Open-Meteo and does not require an API key:

~~~text
!weather Seattle
!wx Seattle
!forecast Seattle
!temp Seattle
!weather set Las Vegas
!weather
!wx
!weather clear
~~~

Use `!weather set <city>` to save a personal default location. Quoted city names
are supported, so `!weather set 'Las Vegas'` works too. After saving it, use
`!weather` or any weather alias without a city. Setting it again replaces the
previous default; `!weather clear` removes it. Defaults are saved by your
authenticated IRC account when available, or by network and nickname, and
survive bot restarts. Set `default_units` to metric or imperial.

## Steam

Steam lookups use Steam's public store and charts endpoints and do not require
an API key:

~~~text
!steam Portal 2
!game Baldur's Gate 3
!steam info 620
!steam info https://store.steampowered.com/app/620/
!steam genre FPS
!steam genre RPG
!steam top
~~~

A title search returns one best match, its Steam store link, and a `more
matches` search link for sequels, DLC, or similarly named games. `genre` opens
the matching Steam tag page. `top` reports the current #1 most-played Steam
game and its recent peak when available, plus a link to the full most-played
charts. Game details are kept concise; if a
requested details response exceeds the configured IRC message limit, GoBot
sends the full response by private message and tells the channel that it is
messaging the requester. Configure `plugins.steam.timeout_seconds` and
`plugins.steam.max_length` as needed.

## IMDb title search

Search IMDb movie, film, series, episode, and other title suggestions without
an API key:

~~~text
!imdb inception
!imdb the matrix
!imdb spirited away
~~~

GoBot uses IMDb's keyless JSON suggestion endpoint to return up to
`plugins.imdb.max_results` matches with the title, year, type, principal cast
when available, and a direct IMDb link. Results are kept to one IRC line and
bounded by `plugins.imdb.max_length` UTF-8 bytes and the IRC protocol's
512-byte wire-line limit, whichever is smaller. All response paths use the
same byte-aware limit. The `🎥` marker is deliberately a single Unicode code
point without a U+FE0F variation selector. Variation selectors, invisible
format controls, IRC controls, and line breaks are removed from returned IMDb
metadata to avoid formatting injection and an avoidable source of width
differences in terminal clients, including older Mosh terminal combinations.

This is not HTML scraping and it is not IMDb's official GraphQL API. IMDb's
official non-commercial datasets are bulk downloads, while the official API
is a separate subscription product that requires credentials and an API key.
The keyless suggestion endpoint is undocumented and may change; if it is
unavailable, GoBot returns a single-line temporary-unavailable response.

Optional settings:

~~~yaml
plugins:
  imdb:
    enabled: true
    timeout_seconds: 8
    max_length: 320
    max_results: 3
    cooldown_seconds: 5
~~~

## Lyrics search

Find a song on Genius and return its canonical lyrics page as one bounded IRC
line:

~~~text
!lyrics Paranoid Android
!lyric artist - song title
!genius song title
~~~

The command searches Genius's public API, selects a song result, validates the
returned host, and provides one `https://genius.com/...` link. GoBot does not
download or reproduce lyric text. The Genius API requires a client access
token; keep it in `.env` or the service environment rather than
`config.yaml`:

~~~text
BOT_GENIUS_ACCESS_TOKEN=your-genius-client-access-token
~~~

Missing credentials, authentication failures, empty results, upstream errors,
invalid URLs, and malformed third-party text each produce a clear single-line
response. Queries and returned metadata reject control characters, invisible
formatting characters, variation selectors, and line breaks. Responses are
bounded by `plugins.lyrics.max_length` and the IRC 512-byte wire-line limit.
Metadata is shortened before the link; if an unusually long canonical URL
would not fit, GoBot uses Genius's short song URL so the single link remains
complete and usable.

Optional settings:

~~~yaml
plugins:
  lyrics:
    enabled: true
    timeout_seconds: 8
    max_length: 320
    cooldown_seconds: 5
~~~

## Horoscope

Fetch today's horoscope by zodiac sign. The sign is saved for your nickname:

~~~text
!horoscope aries
!horoscope
!zodiac
~~~

The public daily horoscope API requires no key. GoBot keeps the response to one
compact IRC message and allows a fuller paragraph when it fits the configured
preview length. If the paragraph is longer, it is shortened and gets a
readable `Read more` link for the sign's daily horoscope page. The preview
length defaults to 360 characters and can be changed with
`plugins.horoscope.max_summary_length` (120–400 characters). For example, a
Virgo response links to the [Virgo daily horoscope
page](https://astrology.com.au/horoscopes/daily-horoscopes/virgo).

## Urban Dictionary

Look up a slang term. Add a result number for another definition:

~~~text
!urban yeet
!u yeet 2
!ud doomscrolling
~~~

GoBot returns one shortened definition and permalink. User-submitted text is
treated as untrusted: IRC control characters are stripped and output length
is bounded. The `1/10` notation means the first definition out of ten returned
by Urban Dictionary; it is not random. Add a number to select another result,
such as `!urban yeet 2`.

## XKCD

~~~text
!xkcd
!xkcd latest
!xkcd 353
~~~

GoBot uses XKCD's official JSON interface and returns the number, title, date,
and link. The interface supports latest and numbered comics, not full-text
search.

## Personal radio

Use `!radio` with your saved ListenBrainz username, or `!radio <username>` for
a one-off lookup that does not change your saved default. It shows the
current ListenBrainz track and identifies the station when possible.
It works with third-party stations: the submitting
client can provide a `radio_station` or `station_name` field in
`track_metadata.additional_info`. These are optional client fields, not
standard ListenBrainz fields. GoBot can also recognize SomaFM and Radio
Paradise from their domains in `music_service` or `origin_url`, or from
their names in `music_service_name`.

GoBot never requests or shares those source URLs. If the player only sends
completed plays, `!radio` explains there is no live update without presenting
history as live. If the player (for example, Navidrome) sends a current track
without recognizable station metadata, GoBot shows that track as
`[Station not reported]`. GoBot shows a Lounge24 station submission as a
broadcast and does not claim that the user is listening.
`!np` still shows current or last-played tracks as before.
`!radio` respects the `listenbrainz` opt-out as well as the `radio` opt-out.

## Lounge24 Radio

Use `!l24` or `!lounge24` in a channel or PM to see the station's current track and open the
[Lounge24 Radio player](https://radio.aklein.studio/public/lounge24_radio).
The command takes no arguments and reads the station's public
[AzuraCast now-playing metadata](https://azuracast.com/docs/developers/now-playing-data/#standard-now-playing-api).
It does not open the audio stream, use ListenBrainz, or need an account or key.
GoBot briefly shares results across networks to limit requests. If the station
reports that it is offline, or the track cannot be checked, the reply still
includes the station link and does not show an old track as live.

The `radio` plugin is enabled by default. Set `plugins.radio.enabled: false`
or use a `radio: false` channel override to disable all three radio commands
independently of `!np`. Disabling ListenBrainz does not disable `!l24` or
`!lounge24`.

## ListenBrainz

Public now-playing and recent listens use the [ListenBrainz API](https://listenbrainz.readthedocs.io/en/latest/users/api/core.html).
No API key, user token, password, or developer application is required by GoBot:

~~~yaml
plugins:
  listenbrainz:
    enabled: true
    timeout_seconds: 15
~~~

Use your **ListenBrainz** username once; GoBot remembers it on the current IRC
network, for your authenticated account (or your nickname when unauthenticated):

~~~text
!listenbrainz music_fan
!lb
!np
!last
~~~

The response reports the current track, falling back to the most recently
played track, with a ListenBrainz profile link when it fits one IRC line.
If `track_metadata.additional_info.media_player` or `submission_client` is
`Lounge24 Radio` (case-insensitive, ignoring surrounding whitespace), the reply
includes the fixed ASCII label `[Lounge24 Radio]` before the username. This uses
the listen's submitted source metadata, never its title, artist, username, or
URLs. Other sources keep their existing output. The label does not change
`is listening to` for current tracks or `last played` for history; absent or
malformed optional source metadata is ignored without failing the lookup.
An empty recent history is reported explicitly. If the optional now-playing
endpoint fails or stalls, GoBot still tries recent listens and marks the result
`now playing unavailable` rather than claiming it is current. The first request
uses at most five seconds (or one third of the configured overall timeout),
leaving time for the recent-listen fallback and one bounded transient-error
retry. A quick transient or malformed now-playing response is retried once
within its original five-second budget; recent history also gets one bounded
retry for transient failures or invalid data. Every response must pass the same
validation, and missing users, redirects, and HTTP 429 responses are not retried.
Complete outages are reported honestly, with a profile link and a
distinct timeout message; they are never treated as an empty history.
Metadata is cleaned for IRC and
terminal clients, including removal of invisible variation selectors.
Lookups share the provider's one-request-per-second limit across all networks;
GoBot honors rate-limit reset/Retry-After headers and bounds concurrent work.
Fully successful, nonempty public-profile results are reused for five seconds
across PMs, channels, aliases, and networks; overlapping lookups for the same
profile share one request sequence. Saved username preferences remain
network/IRC-identity scoped, and each reply goes only to its requesting target.
Errors, empty history, and partial `now playing unavailable` results are not
cached, so they cannot mask recovery. Expired results are never served as
current, and the in-memory cache is capped at 128 profiles.
The timeout covers both calls and rate-limit waits (1–30 seconds; default 15).
Upstream outages and missing users are reported without overwriting a saved
default. Public track information can be shown in a channel: these saved
preferences are not private or proof of ownership of a music account.

### Migrating from Last.fm

- `!lastfm` remains a compatibility alias, but now queries **ListenBrainz**.
- Old `plugins.lastfm.enabled` settings and per-channel `lastfm` opt-outs are
  translated in memory on startup/reload. Explicit `listenbrainz` settings take
  precedence. Update configuration names to `listenbrainz` when convenient;
  `BOT_LASTFM_API_KEY` and the old `api_key` setting are no longer used.
- Last.fm nickname defaults remain untouched in storage, but are **not** reused
  as ListenBrainz usernames. Run `!listenbrainz <your-username>` to set a new
  default. This avoids incorrectly identifying a different service's account.
- Rebuild and restart GoBot to install this change. No database migration or
  token is required for the lookup plugin.

GoBot only **reads** listening history; it has never submitted scrobbles.
To move actual scrobbling, sign in to [ListenBrainz](https://listenbrainz.org/)
with your MusicBrainz account, import your Last.fm history through ListenBrainz's
settings, and configure a [supported player/scrobbler](https://listenbrainz.org/add-data/)
to submit to ListenBrainz. A submitting client may need your private ListenBrainz
user token from [ListenBrainz settings](https://listenbrainz.org/settings/);
do not put it in IRC or GoBot configuration. Creating an application on the
MetaBrainz applications page is not needed for GoBot's public lookups.

## Cats

~~~text
!cats
!cat
~~~

The Cats plugin uses the public catfact.ninja endpoint, requires no key,
returns one cleaned and length-limited message, and does not download images.

## Status and uptime

With a hostname or HTTP(S) URL, these commands check that website from the
GoBot host, independently of the IRC network:

~~~text
!status example.org
!status https://example.org/health
!ping example.org
!ping https://example.org/
!uptime example.org
~~~

Bare hostnames default to HTTPS. Results include the HTTP status code and
elapsed HTTP response time (including connection setup and redirects), not
ICMP ping/round-trip time. HTTP 403/404/429 responses still mean the server
responded; they are reported accurately rather than called a connection
failure. DNS, TLS verification, timeout, and blocked-target failures are
reported separately. A single check cannot measure a remote site's historical
uptime, including when invoked as `!uptime <target>`.

Only public HTTP(S) targets on ports 80/443 are allowed. Credentials, private,
loopback, link-local, shared, reserved, and other special-purpose addresses
are blocked, including redirects and DNS answers containing a private address.
Connections are pinned to validated IPs; environment proxies are disabled and
TLS certificates are verified. Response headers and redirects are bounded,
page bodies are not read or parsed, and URL query parameters/fragments are not
echoed. Up to four checks can run concurrently across networks. Configure
`plugins.status.timeout_seconds` from 1 to 15 seconds (default 6); existing
command cooldowns also apply.

Without a target, the commands retain their original local-only behavior and
do not call an external service:

~~~text
!status
!uptime
!ping
~~~

The response includes connection state, process uptime, configured network, and
message/command counters. It is useful for a quick IRC-side health check.

## Definitions

Look up one English word using the public Free Dictionary API, with an English
Wiktionary fallback when the primary service is unreachable or lacks the entry:

~~~text
!define resilient
!def resilient
!dictionary resilient
~~~

GoBot returns the first concise definition and part of speech in one bounded
message. No API key is required. The lookup is English-only and third-party
text is cleaned before it is sent to IRC.

Proper nouns such as `!define Linux` can be found through Wiktionary. Fallback
answers include the entry link. Coverage is not universal; failure messages
distinguish an unavailable lookup from a definitive statement that no word
exists. Use `!wiki Linux` for an encyclopedia summary.

## Calculator and unit conversion

Calculator expressions are evaluated locally with a small parser; GoBot never
executes shell commands or arbitrary code:

~~~text
!calc 2*(3+4)
!math 100 / 4
!convert 10 km to mi
!convert 32 f to c
~~~

Supported conversions include temperature, length, mass, and volume. Keep
expressions short and use `+`, `-`, `*`, `/`, and parentheses.

## Reddit lookup

Posting a Reddit URL still uses the automatic URL-title plugin. Use `!reddit`
when you want Reddit-specific metadata for a particular post or one current
post from a subreddit:

~~~text
!reddit https://www.reddit.com/r/golang/comments/example/post-title/
!r https://www.reddit.com/r/golang/comments/example/post-title/
!reddit r/linux
!reddit https://www.reddit.com/r/linux/
!r r/golang
!r top r/linuxmemes
!r r/linuxmemes rising
~~~

The response contains the post title, author, subreddit, score, comment count,
and canonical Reddit URL in one compact message. Both `r/subreddit` and full
Reddit subreddit URLs are accepted. GoBot prefers Reddit's public JSON
endpoint, then falls back to the corresponding public RSS feed when JSON is
temporarily blocked or throttled. RSS does not reliably include scores or
comment counts, so those fields are omitted rather than shown as false zeroes.
For individual posts, a final oEmbed title fallback can still provide the
title when Reddit rate-limits both metadata endpoints.
For subreddit lookups, an optional sort selects the first post from Reddit's
`best`, `hot`, `new`, `top`, or `rising` listing. Put the sort before or after
the subreddit; for example, `!r top r/linuxmemes` returns the current #1 post
from the subreddit’s top listing, while plain `!r r/linuxmemes` remains the
newest-post lookup. Sort modifiers are only for subreddit lookups, not
individual post URLs. Explicit non-default sorts are labeled in the response.
Only recognized Reddit hosts and paths are accepted; arbitrary URL fetching is
not performed by this command.

## GitHub lookup

The GitHub plugin uses the public GitHub REST API and keeps every response to
one bounded IRC message. It accepts repository names, GitHub URLs, issues,
pull requests, releases, commits, users, and repository searches:

~~~text
!github variablenix/GoBot
!gh https://github.com/variablenix/GoBot/issues/1
!github variablenix/GoBot#12
!github variablenix/GoBot releases
!github user octocat
!github search go irc bot
~~~

Repository responses include a short description, stars, forks, open issues,
language, and a link. Issue and pull-request responses include the title,
state, author, comments, and link. Search returns up to three compact
repository matches. Invalid hosts and malformed references are rejected
locally; GitHub response text is cleaned before it reaches IRC.

Authentication is optional. A token can increase the public API rate limit,
but GoBot only performs read-only lookups and never needs repository write
permissions. Keep the token out of `config.yaml` in deployments:

~~~env
BOT_GITHUB_TOKEN=your-optional-read-only-token
~~~

The token is sent only to `api.github.com` over HTTPS. Leave it empty when the
anonymous public API limit is sufficient.

## Grabbed channel lines

The `grab` plugin lets users save memorable lines without keeping a complete
transcript of the channel in memory. GoBot remembers only the latest message
from each nickname in the current channel; a line is written to BoltDB only
when someone explicitly grabs it:

~~~text
!grab Alice
!lgrab Alice
!grabr
!grabr Alice
!grabs deployment
~~~

`!grab <nick>` saves that nickname's latest message. `!lgrab` repeats their
most recently saved line, `!grabr` shows a random saved line, and `!grabs`
searches saved nicknames and text. Search results are limited to three compact
matches so the plugin cannot flood a channel. Duplicate lines are ignored and
each nickname is limited to the configured number of saved lines. The plugin
supports ordinary messages and `/me` actions, strips IRC control characters,
and adds a zero-width separator after the first nickname character to avoid
unwanted highlights.

~~~yaml
plugins:
  grab:
    enabled: true
    max_length: 320
    max_quotes_per_user: 20
~~~

The saved lines are scoped by network and channel and survive restarts. The
plugin does not expose a command to dump the entire database.

## Linux kernel versions

`!linux` and `!kernel` fetch the current release-line summary from
`kernel.org` and return it as one bounded IRC message:

~~~text
!linux
!kernel
~~~

The lookup is read-only, has a short timeout, limits the response body, and
does not accept arbitrary URLs. It requires no API key:

~~~yaml
plugins:
  linux:
    enabled: true
    timeout_seconds: 8
    max_length: 260
~~~

## Foods and drinks

Foods is a local, data-driven suggestion plugin. It does not call a food API
or send user input to a third-party service. Each request produces one short
IRC message:

~~~text
!food
!food ramen
!food pork
!food steak
!beer guinness
!beer
!korean
!japanese
!sushi
!ramen
!chinese
!cantonese
!mandarin
!sichuan
!hunan
!shanghai
!beijing
!dongbei
!yunnan
!xinjiang
!burrito
!vietnamese
!filipino
!french
!spanish
!turkish
!middle-eastern
!german
!british
!irish
!polish
!portuguese
!greek
!soda
!juice
!water
!smoothie
!mocktail
!pizza
!tea nickname
~~~

The built-in lists include a broad `food` collection, beer styles from pale
ales and IPAs through lagers, stouts, sours, Belgian, farmhouse, and historical
styles, plus Korean, Japanese, sushi, ramen, Chinese, Indian, Thai, Mexican,
Italian, Mediterranean, American, pizza, taco, burrito, burger, pasta, dessert,
snack, coffee, tea, wine, Vietnamese, Filipino, French, Spanish, Turkish,
Ethiopian, Brazilian, Caribbean, Indonesian, Persian, and Middle Eastern
categories. European lists include German, British, Irish, Scottish, Welsh,
Portuguese, Greek, Polish, Ukrainian, Russian, Swedish, Norwegian, Danish,
Finnish, Dutch, Belgian, Austrian, Swiss, Czech, Hungarian, Romanian, and
Georgian dishes. The catalog also includes Moroccan, Nigerian, South African,
Peruvian, Argentinian, Chilean, Colombian, Venezuelan, Cuban, Canadian,
Australian, New Zealand, Malaysian, Pakistani, Bangladeshi, Sri Lankan, and
Nepalese dishes. Chinese regional lists include Cantonese, Northern Chinese
(available as `!mandarin`), Sichuan, Hunan, Shanghai, Beijing, Dongbei,
Yunnan, and Xinjiang dishes. `!foods` is an alias for `!food`; country and regional aliases
such as `!de`, `!uk`, `!ie`, `!pt`, `!gr`, `!pl`, `!ua`, `!ru`, `!se`, `!no`,
`!dk`, `!fi`, `!nl`, `!be`, `!at`, `!ch`, `!cz`, `!hu`, `!ro`, `!br`, `!pe`,
`!ar`, `!cl`, `!co`, `!ve`, and `!nz` are also available.

The cuisine lists are intentionally broad and easy to extend. They include
common dishes, regional specialties, street food, desserts, and familiar
variants such as `double cheeseburger`, `triple cheeseburger`, and several
burrito styles. Add one dish per line to a list in `data/foods/`; changes are
loaded when GoBot starts.

### Non-alcoholic drinks

Drink lists are local and include everyday beverages as well as international
styles. Use `!drinks` for a general suggestion or a focused command such as
`!soda`, `!juice`, `!water`, `!smoothie`, `!milkshake`, `!lemonade`,
`!mocktail`, `!energy-drink`, `!sports-drink`, `!hot-chocolate`, `!kombucha`,
or `!bubble-tea`. Coffee and tea remain available through `!coffee` and
`!tea`, while alcoholic suggestions remain under `!beer` and `!wine`.

Each drink list is one item per line under `data/foods/`, and the output is
bounded to one IRC message just like the cuisine lists.

`!food` accepts a search term as well as a category. For example, `!food pork`
searches the complete catalog for matching dishes, while `!beer guinness`
searches only the beer list. Matching is case-insensitive and supports
multi-word terms. If no item matches, the command keeps its friendly random
suggestion behavior and treats the text as an optional nickname.

## Sports

`!sports` returns one random sport from the local catalog. `!sport` is a short
alias, and an optional nickname makes the response more personal:

~~~text
!sports
!sport Alex
~~~

The catalog covers team sports, individual and racket sports, combat sports,
water and winter sports, motorsports, strength sports, adaptive sports, and
esports. Add one sport per line to `data/sports.txt`; the file is loaded when
GoBot starts. Every response is bounded to one IRC message.

## Cars

`!car` returns one random entry from the local car catalog; `!cars` is an
alias. Entries cover affordable daily drivers, trucks, SUVs, EVs, luxury cars,
classics, and sports and supercars. Each entry includes an approximate
production span. The bundled catalog includes hundreds of entries from brands
such as Bugatti, Ferrari, Lamborghini, McLaren, Pagani, Porsche, Rolls-Royce,
Koenigsegg, Rimac, Lucid, and major international manufacturers:

~~~text
!car
!cars Alex
~~~

The catalog is intentionally local and easy to extend rather than pretending
to be a perfect worldwide vehicle registry. Add one make/model entry per line
to `data/cars.txt`; entries can include a year range such as
`Toyota Corolla (1966-present)`. The optional configuration is:

~~~yaml
plugins:
  car:
    enabled: true
    data_file: "data/cars.txt"
    max_length: 240
~~~

Lists are plain text, one item per line, under `data/foods/`. Operators can
extend or replace them without changing Go code:

~~~yaml
plugins:
  foods:
    enabled: true
    data_dir: "data/foods"
    max_length: 240
~~~

An optional nickname after a category produces a single targeted suggestion,
such as `Tea pick for Sam: genmaicha`. The plugin is bounded to one response
and local list lookups, so it does not create an external-request or flooding
hotspot.

## Magic 8-Ball

~~~text
!8ball Will this deploy cleanly?
!8 Should I order pizza?
!eightball Is the channel ready?
~~~

Responses come from quotes/eightball.txt, one per line. Prefix a response with
green|, yellow|, or red| to control its IRC color. Unprefixed responses remain
readable without color. Each request produces one bounded message.

Pool's separate 8-ball mode uses `!pool 8 <nick>`, `!pool8 <nick>`, or
`!8pool <nick>`; `!8ball` is reserved for questions to the magic 8-ball.

## Doobie countdown

The `doobie` plugin provides a timed, local-only social countdown. Use either
command directly:

~~~text
!doobie
!420
~~~

Standalone `$doobie` or `$420` tokens in a channel message trigger the same
sequence, including punctuation such as `Who wants to smoke a $doobie?`. The
common `$dooblie` spelling is accepted as well. The default output is:

~~~text
📜 3... Grinding...
👅 2... Rolling...
🔥 1... Sparking...
Spark it up and pass it around! 🔥🍁
~~~

The first line is immediate and the remaining lines are separated by the
configured delay. The closing line is selected randomly from the local
`quotes/doobie.txt` catalog and is sent in green. Each sender has a 15-second
cooldown, and only one countdown can run in a channel at a time. No network
calls or database storage are used; pending timers are cancelled if the plugin
is disabled. Configure it under `plugins.doobie` with
`countdown_delay_seconds` (0–60, default 1), `cooldown_seconds` (1–3600,
default 15), and `quotes_file`.

## Fun text catalogs

The `fun` plugin provides local text without making an external request. Each
command returns one randomly selected, bounded line. The yo-momma catalog is
organized around classic joke categories such as size, age, smell, silliness,
work, food, technology, and everyday mishaps. It is playful and non-targeted:
operators should remove any entries that do not fit their channel's tone.

~~~text
!yomomma
!yo
!oneliner
!one
!pun
!puns
!wisdom
!wise
~~~

The catalogs are stored under `data/fun/`:

- `yo_momma.txt`: categorized yo-momma jokes, including fat, skinny, tall,
  short, old, smelly, stupid/silly, loud, broke, clumsy, food, technology,
  school, sports, and other classic joke themes
- `one_liners.txt`: short original one-liners
- `puns.txt`: short original puns
- `wisdom.txt`: original/adapted wisdom lines without questionable attribution

They are intentionally curated rather than presented as an exhaustive list of
every joke or quotation. Add one line per entry; GoBot loads the files when it
starts. The plugin is configured as follows:

~~~yaml
plugins:
  fun:
    enabled: true
    data_dir: "data/fun"
    max_length: 240
~~~

The catalogs are local and editable, so operators can remove a line or adapt
the tone of a channel without changing Go code.

## Attack actions

The `attack` plugin provides short, playful target-based actions and messages:

~~~text
!attack slap Alice
!slap Alice
!hug Alice
!flirt Alice
!compliment Alice
!high5 Alice
!gift Alice
!spank Alice
!attack pokemon Alice
!strax
~~~

The canonical form is `!attack <style> [nick]`; most styles require a nickname.
Aliases include `!bite`,
`!fight`, `!glomp`, `!insult`, `!kill`, `!lart`, `!present`, `!spank`,
`!stab`, `!bdsm`, `!clinton`, `!trump`, `!lurve`, and `!pokemon`, plus
CloudBot-style aliases such as `!end`, `!sexup`, `!jackmeoff`, `!dominate`,
`!spar`, `!challenge`, and `!luff`. `!strax`, `!nk`, and `!westworld`
also work without a target. Action styles use standard IRC CTCP ACTION
formatting, so clients usually render them like `/me` messages; compliment,
flirt, insult, lurve, pokemon, strax, nk, and westworld use ordinary messages.
Targets must be a single IRC-style nickname. Targeting GoBot or `self` makes
GoBot perform the playful action toward the sender. Templates are built in,
capped to short safe text, and contain no real-world instructions.

## Firearm and weapons catalog

The `weapons` plugin is a lightweight reference/randomizer for firearm and
weapons terminology. It returns names and broad categories only; it does not
provide instructions, construction details, acquisition advice, or tactical
guidance. Generic commands choose from the whole catalog, while category
aliases narrow the result:

~~~text
!firearm
!guns pistol
!rifle
!shotgun
!smg
!grenade
!explosives
~~~

The catalog includes civilian, historical, sporting, military, launcher,
grenade, and high-level explosive terms. Keep the default output limit in
place to ensure one short IRC response. Operators can edit `data/weapons.txt`
or disable the plugin with `plugins.weapons.enabled: false`.

~~~yaml
plugins:
  weapons:
    enabled: true
    data_file: "data/weapons.txt"
    max_length: 240
~~~

## Cheers

~~~text
!cheer
!yay
~~~

GoBot also responds to a message containing \o/, with a per-channel cooldown:

~~~yaml
plugins:
  cheer:
    enabled: true
    cheers_file: "quotes/cheers.txt"
    automatic_cooldown_seconds: 15
~~~

Responses come from quotes/cheers.txt, one family-friendly response per line.

## Ask / questions

Ask GoBot a general question with any of these aliases:

~~~text
!ask how dangerous is extreme dehydration?
!question what is the Linux kernel?
!q what does TLS protect?
~~~

The `!ask` plugin uses DuckDuckGo Search Assist first when
`search_assist_enabled` is enabled. This is a best-effort integration of the
Search Assist request used by DuckDuckGo's web results, not a documented public
API; it may be disabled if DuckDuckGo changes the page or endpoint. The plugin
then uses a local Chromium/Chrome browser to read the rendered Search Assist
card when the lightweight request has no answer, with DuckDuckGo's
keyless Instant Answer endpoint and Wikidata as independent fallbacks. Search Assist and
DuckDuckGo summaries may be backed by encyclopedia sources; GoBot presents
them as bounded answers and links to a cited source
when one is provided. Query framing is normalized across common definition,
relationship, origin, release, publication, debut, launch, genre, and date phrases.
Relationship and temporal questions use intent checks and structured Wikidata
claims where available, so a generic entity description is not reused as the
answer to a specific person or date question. Search Assist also tries one
bounded, intent-preserving framing variant for indirect opinion questions.
Relationship claims cover
creators, developers, founders, authors, inventors, and directors. For
open-ended questions that do not produce a structured answer, the plugin can
inspect the rendered DuckDuckGo result cards. It selects the most relevant
visible result, fetches a bounded public HTML excerpt (or Reddit's public JSON
for a Reddit post), and attributes the excerpt to that result. This is source
text rather than an AI-generated synthesis; if fetching is unavailable, the
DuckDuckGo snippet is used. A sender-specific cooldown prevents repeated
lookups from becoming a flood source. If DuckDuckGo's rendered page is
unavailable or presents an anti-automation challenge, open-ended, procedural,
opinion, comparison, and controversy questions also use the bounded Bing
public-search fallback described below.

Simple named-subject questions also use that public-search fallback when Instant
Answers and structured Wikidata lookups have no answer, before the final
Wikipedia attempt. A subject does not need an encyclopedia entry to receive a
cited excerpt. These results must mention the requested subject as whole words;
an unrelated first result is not accepted. If an origin page loses the subject
context, a relevant search snippet is retained instead. `search_results_enabled`
controls this path too; relationship and date questions keep their existing
intent-specific checks.

[Duck.ai chat and Search Assist](https://duckduckgo.com/duckduckgo-help-pages/results/ai-assisted-answers)
are separate features. GoBot reads accessible
Search Assist answers; it does not fetch a user's Duck.ai conversation or
guarantee the same wording as a chat model. Public-result fallbacks are cited
source excerpts, not relabeled AI answers. Provider challenges are not bypassed.

Price and comparison questions such as `!ask how much do dirt bikes cost vs GoKarts?`
use Search Assist or attributed web excerpts, never a generic entity description
as a substitute for the comparison. A bounded comparison retry normalizes `vs`
and compound word boundaries while retaining both subjects. Browser extraction
waits for answer text with a source link instead of stopping at the empty Search
Assist heading, and supports expanded answer cards. Browser requests share one
slot across networks to limit memory use on small hosts.

Both the lightweight and browser lookups explicitly request Search Assist using
the `assiston=1` web route published in DuckDuckGo's [official bang catalog](https://duckduckgo.com/bang.js)
for `!assist`. The no-answer search link requests it too. This avoids relying on
the normal search page's automatic answer-display setting, but is not a public
Search Assist API, a challenge bypass, or a guarantee of an answer for every query.

The lightweight request gets a 650 ms head start, and inline Search Assist
payloads are accepted without an extra script fetch. If it has not returned an
answer, browser and intent-appropriate independent fallbacks run concurrently
instead of waiting through each other's timeouts. A ready fallback waits up to
200 ms for a Search Assist answer, then cancels slow losing providers instead
of waiting for their full timeouts. Losing work is joined, including browser cleanup; the
single-browser limit still applies across networks. A search-result excerpt
with an existing snippet gets at most 600 ms to refresh from its origin before
returning the attributed snippet. Sources without snippets retain their normal
bounded fetch budget.

For explicit `X vs Y` / `X versus Y` comparisons, a search-result fallback must
mention both distinct subjects; a fast one-sided result cannot preempt an
in-flight Assist answer. If an origin refresh loses that context, a complete
attributed snippet is retained instead. This lexical safeguard applies to
search excerpts, not to generated Assist paraphrases.

The first pass retains the 300 ms normalized retry and an original-question
request after 500 ms. Fast empty replies can exhaust those attempts before a
generated answer is ready. For request budgets of at least 12 seconds, GoBot
starts recovery with four seconds still left inside the original deadline if
initial providers are still pending. Those providers retain their original
deadlines and may still supply the winning answer.

If every initial provider misses earlier, recovery starts then instead. Budgets
of at least six seconds with two seconds still remaining allow one HTTP-only
recovery pass after a 750 ms pause. It revisits the original question up to
three times, with 800 ms and 1.5 second
gaps, and caps each Assist attempt at 1.2 seconds. Enabled free HTTP fallbacks
race alongside it; another browser pass is never launched. After the pause,
recovery work has a four-second cap and never extends the original command
deadline. There are at most six lightweight Assist page attempts per command, each of which may
also fetch one preload script. Successful first-pass answers do not wait for
recovery. Short deadlines and disabled providers keep their opt-outs.

HTTP 401, 403, and 429 responses, and HTTP 503 responses with `Retry-After`,
stop further lightweight Assist requests for that command, including recovery;
independent fallbacks remain available. This does not bypass provider challenges
or retry indefinitely. All workers are canceled and joined before returning,
failed lookups are not cached, and a recovered answer still produces one normal
IRC reply with the existing cooldown, source, sanitization, and length limits.
No paid service, new API key, or configuration change is required.

The plugin is configured under `plugins.ask`:

~~~yaml
plugins:
  ask:
    enabled: true
    search_assist_enabled: true
    search_assist_browser_enabled: true
    search_results_enabled: true
    browser_path: ""
    duckduckgo_enabled: true
    wikidata_fallback: true
    max_length: 360
    max_response_chars: 240
    timeout_seconds: 15
    cooldown_seconds: 15
    cache_seconds: 300
~~~

No credential or `.env` setting is required. The rendered fallback requires a
Chromium/Chrome executable; Docker images include Chromium, while systemd
deployments should install Chromium or set `browser_path`. Search Assist is a
best-effort integration of DuckDuckGo's web request rather than a documented
API, so it can be disabled if DuckDuckGo changes the endpoint. When
`search_results_enabled` is true, the same browser fallback may read normal
result cards and fetch only public HTTP(S) pages on ports 80/443, with bounded
timeouts and response sizes. Private, local, and non-HTTP destinations are
rejected. The response is sanitized,
limited to one IRC line, and includes a cited source link when available.
If DuckDuckGo's rendered page is unavailable or presents an anti-automation
challenge, GoBot makes one bounded Bing public-search result lookup for
open-ended, procedural, opinion, comparison, controversy, and definition questions, then
applies the same relevance, URL-safety, and excerpt rules.
Each provider has a bounded sub-timeout so a slow Search Assist request cannot
consume the entire lookup window; transient DuckDuckGo Instant Answer failures
are retried within the same invocation. Successful answers are cached in memory
for `cache_seconds` (default five minutes), keyed by normalized question text.
If no provider has a usable answer, GoBot returns a clearly labeled
`Search Assist / web results` link, not a generic "can't answer" message or a
fabricated answer. Long queries are shortened before URL encoding so the link
remains valid within the IRC byte budget. This is still a best-effort service,
not a guarantee that every question has an available sourced answer.

## Daily bonus

The `daily` plugin adds a persistent `!daily` command:

~~~yaml
plugins:
  daily: {enabled: true, bonus_xp: 25}
~~~

Each authenticated account can claim once per UTC calendar day, regardless of
channel or network. Users without an authenticated account are limited by
network and nickname. Different users may claim independently; this is not a
single shared server-wide claim. The reward is added to the Duck Hunt XP
profile for the channel where the claim is made, so Duck Hunt must be enabled
globally and in that channel. Claims survive restarts through the configured
Bolt database. Daily tracks the consecutive UTC-day claim streak separately
from Duck Hunt's XP and level progression.

After changing `config.yaml`, an owner can send GoBot a private `reload`
message to apply reloadable plugin settings without reconnecting. Changes to
`.env` still require a service restart because systemd reads that file when the
process starts.

## Wikipedia

Search English Wikipedia with either alias:

~~~text
!wiki Linux
!wikipedia FreeBSD
~~~

GoBot tries an exact article title, then searches Wikipedia if needed.
max_summary_length controls response length.

## Channel utilities

~~~text
!seen nickname
!tell nickname message for them
!karma project
!luv nickname
project++
project--
!roll d20
!roll 2d6
!quote
!choose pizza | tacos | burgers
!time America/Los_Angeles
!time Seoul
!time Bangkok
!car
!stats
!chanstats
!channelstats
!status
!define resilient
!calc 2+2
!convert 10 km to mi
!reddit https://www.reddit.com/r/example/comments/abc123/post/
~~~

- seen reports where and when a nickname last spoke in the current channel.
  Records are scoped to both network and channel in BoltDB; private messages
  are never stored, and lookups in private messages or other channels cannot
  disclose channel history. Legacy unscoped records are not displayed because
  their origin cannot be verified. A new channel message establishes a safely
  scoped record after upgrading.
- tell queues a message and delivers it when the addressed nickname next speaks.
- karma tracks case-insensitive thing++ and thing-- changes.
- luv awards the named nickname one persistent blue-heart point with `!luv
  nickname`; totals are case-insensitive and scoped to the current IRC network.
  Responses use 💕 for the kindness action and 💙 for the recipient's score,
  for example: `💕 me spreads kindness to nick. nick now has 58 💙 points!`
- thing++ and thing-- also work as standalone ordinary chat messages. GoBot
  confirms each update in one compact line, replacing `<nickname>` with the
  actual nickname being changed, such as
  `🆙 Karma boost! KnownSyntax gained 1 karma ✨ (🎯 1 in #chat | 🌐 2 global)`;
  command messages are not treated as karma changes.
- In a channel, Karma reports the channel total and the global total, for
  example `🎯 9 in #chat | 🌐 19 global`; private messages report global Karma.
- Positive karma milestones at +10, +25, +50, and +100 add a highlighted
  trophy notice when the total crosses the threshold.
- dice accepts NdN notation or a single number such as !roll 20, meaning 1d20.
  It allows up to 100 dice and 10,000 sides per die and uses secure random
  values.
- quote reads the configured quote sources; see
  [Banter and fortune](banter-fortune.md).
- choose randomly selects between two to twenty pipe- or comma-separated
  options.
- time accepts full IANA timezone names and common city shortcuts such as
  `Seoul`, `Bangkok`, `Tokyo`, `London`, and `New York`; full names such as
  `Asia/Seoul` remain supported. Weather already accepts city names through
  Open-Meteo geocoding.
- channelstats reports message totals, distinct users, and the top five users
  for the current channel. It is persisted in BoltDB.

## Help and aliases

~~~text
!help
!help weather
!help blackjack
!alias
!alias wiki
~~~

!help shows the compact plugin index. !help <plugin> gives detailed usage, and
!alias [command] lists aliases without scanning a long response.
