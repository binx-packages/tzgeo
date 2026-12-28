# tzgeo

The time zone of a place on Earth, for [BinX](https://github.com/binx-lang/compiler): a latitude and a longitude in, `"America/Toronto"` out.

```sh
binx add github.com/binx-packages/tzgeo
```

```
import time
import tzgeo

fn main() -> ! {
  // The port of Montreal.
  let name = tzgeo.zone(45.5019, -73.5674) ?? "UTC"

  let now = time.now().in_zone(time.zone(name))
  print("{name}: {now.format("HH:mm")}")          // America/Toronto: 14:05
}
```

What it does, in short:

- **Right to 50 metres.** Every place 50 metres or more from a border gets the answer of the full borders: 1,825,990 random places were checked, half of them within a kilometre of a border, and none was wrong. The furthest wrong answer was 45 metres from its border.
- **Everywhere.** The seas have their zones, and so do the poles and both sides of the 180th meridian. Every latitude and longitude gives an answer.
- **Nothing to load.** The borders are part of your program (5.5 MB): no file to ship, no network, no start-up time, and next to no memory.
- **Fast.** 3 to 7 million lookups a second on one core.
- **Every line of the package is run by its tests.**

## Functions

Latitude comes first, as people write places. Both are in degrees, north and east positive.

| Function | What it gives |
|---|---|
| `zone(latitude, longitude) -> String?` | The zone's IANA name. |
| `land_zone(latitude, longitude) -> String?` | The same, but none at sea. |
| `zones(latitude, longitude) -> List[String]` | Every zone there: nearly always one, two where a border is disputed. |
| `at_sea(zone: String) -> Bool` | Whether a zone is one of the sea's. |
| `all() -> List[String]` | The 444 zones. |
| `country(latitude, longitude) -> String?` | The country, as its two letters (ISO 3166-1): `"CA"`. None at sea. |
| `countries_at(latitude, longitude) -> List[String]` | Every country that claims the place: nearly always one. |
| `country_of(zone: String) -> String?` | A zone's country: `"CA"` for `"America/Toronto"`. |
| `zones_of(country: String) -> List[String]` | A country's zones. |
| `country_name(country: String) -> String?` | Its name in English: `"Canada"`. |
| `version() -> String` | The release of the borders, `"2026f"`. |

The answer is none (or an empty list) only for what isn't a place: a latitude past 90, a longitude past 180, not a number.

### At sea

A country's zone reaches as far as its waters. Beyond, ships keep a zone every 15 degrees:

```
tzgeo.zone(40.0, -40.0)          // "Etc/GMT+3", in the middle of the Atlantic
tzgeo.land_zone(40.0, -40.0)     // none
```

Mind the sign: `Etc/GMT+3` is three hours *behind* UTC. That is how the IANA names them. Use `land_zone` for a place that must be on land, such as a warehouse: a swapped latitude and longitude often falls in the sea, and this catches it.

### Two zones at once

In Xinjiang people keep Beijing's time and their own; and some borders are disputed, or shared (a river between two countries). `zones` gives both, in alphabetical order, and `zone` the first:

```
tzgeo.zones(43.8256, 87.6168)    // ["Asia/Shanghai", "Asia/Urumqi"], in Urumqi
```

### Countries

Each zone belongs to one country in the IANA time zone database, so a place's zone also gives its country, as exactly as the borders do:

```
tzgeo.country(45.5019, -73.5674)     // "CA", in Montreal
tzgeo.country(44.6995, -73.4529)     // "US", in Plattsburgh, an hour south
tzgeo.country_name("CA")             // "Canada"
tzgeo.zones_of("NZ")                 // ["Pacific/Auckland", "Pacific/Chatham"]
```

A place with a code of its own gives that one, not the country it belongs to: `"PR"` for Puerto Rico, `"HK"` for Hong Kong. Where two countries claim a place, `countries_at` gives both. The database says it takes no side in anybody's claims, and neither does this package.

## How right it is

The borders come from [timezone-boundary-builder](https://github.com/evansiroky/timezone-boundary-builder), 4.1 million points of them. They are simplified so that no point moves by more than 45 metres, then rounded to 1/20,000 of a degree (up to 4 metres), in a way that never makes two borders cross.

| Checked against the full borders | Places | Wrong |
|---|---|---|
| Anywhere, 50 m or more from a border | 999,754 | 0 |
| Within a kilometre of a border on land, 50 m or more from it | 826,236 | 0 |
| Closer than 50 m to a border | 174,010 | 20,912 (12%) |

Go's [tzf](https://github.com/ringsaturn/tzf) allows 111 metres. On the same release of the borders (2026c) and 400,000 other places, the two agree on all but one of the 336,455 that are further than that from a border, and there it's tzf that differs from the full borders.

Close to a border, remember that a phone's position is often off by 10 metres or more too, and that borders in OpenStreetMap are drawn by people.

What it doesn't know: offsets and daylight saving. It gives the zone's name; BinX's `time` does the rest.

## Speed

Nanoseconds per lookup, lower is better: `binx bench` against Go 1.25 with tzf 1.2.5 (`bench/go`), on an Apple M1. "Tuned" is the same code built with `--unchecked`.

| | BinX default | BinX tuned | Go |
|---|---|---|---|
| Places anywhere on the map | 138 | 131 | 317 |
| Around Montreal, near the border with the United States | 173 | 154 | 180 |
| Before the first lookup | 0 | 0 | 155 ms |

| | BinX | Go |
|---|---|---|
| The borders, in the program | 5.5 MB | 9 MB |
| Memory for a program that looks up one place | 2.0 MB (1.8 without tzgeo) | 180 MB allocated while loading |

## New borders

Countries change their zones a few times a year, and timezone-boundary-builder follows. To pack a new release (with Go; it takes 15 seconds and 1.7 GB of memory):

```sh
curl -LO https://github.com/evansiroky/timezone-boundary-builder/releases/download/2026f/timezones-with-oceans.geojson.zip
unzip timezones-with-oceans.geojson.zip
cd tool
go run . pack ../combined-with-oceans.json 2026f > ../borders.bx
go run . points ../combined-with-oceans.json 12000 7 > ../tests/data/places.txt
cd countries
binx run main.bx /usr/share/zoneinfo > ../../countries.bx
```

The same release always gives the same file. `tools/pack.go` describes how it's written, `points` makes the places the tests check, and the last command takes each zone's country from the time zone database that your system has (it must be as new as the borders).

## Testing

`./test.sh` runs the tests and requires every line of the package to run: cities, countries inside others, poles, the 180th meridian, numbers that aren't places, a place every half degree, and 12,000 random places against the full borders.

## Licence

The program is under [Apache-2.0](LICENSE).

The borders (`tables/borders.bx` and `tests/data/places.txt`) contain information from [OpenStreetMap](https://www.openstreetmap.org/copyright), © OpenStreetMap contributors, by way of timezone-boundary-builder, and are available under the [Open Database License](LICENSE-ODbL.md) (ODbL). In short, and not as legal advice: a public program that uses them should say so, for example "Time zone borders © OpenStreetMap contributors" in its credits, and changed borders that you publish must stay under the ODbL. [NOTICE](NOTICE) has the details.
