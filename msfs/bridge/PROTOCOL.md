# fshub bridge protocol (version 1)

The fshub bridge is a small WASM module (`msfs/bridge/wasm`) loaded by MSFS
2024 from the Community folder. It gives out-of-process fshub clients access
to the in-sim WASM-only APIs:

- The EFB **Planned Route API**:
  - EFB → client: the route pushed by "Send Route To Avionics", or the
    current EFB route on request (`fsPlannedRouteGetEfbRoute`).
  - Client → EFB: answers to "Sync Route From Avionics" requests
    (`fsPlannedRouteRespondToRequest`).
- **Calculator code** (`execute_calculator_code`), for the controls that
  SimConnect can't reach: local variables (`L:`), panel events (`H:`),
  input events (`B:`) and any other gauge RPN. A client can run code once,
  or watch the value of an expression and get each change.

The format is built to grow. Future avionics data (FMS performance, VNAV
constraints, holds, ...) adds new message types and record tags. Existing
readers skip what they don't know, so old clients and old bridges keep
working.

There are three layers:

1. **Transport**: two SimConnect client data areas.
2. **Frames**: fixed header, fragmentation, stop-and-wait acknowledgement.
3. **Messages**: a type plus a list of tag-length-value records.

All integers and floats are little-endian. Strings are UTF-8 without a
terminator. Their length is the record length.

## 1. Transport

| Area name               | Written by | Read by | Size       |
|-------------------------|------------|---------|------------|
| `FSHUB.Bridge.ToClient` | bridge     | client  | 8192 bytes |
| `FSHUB.Bridge.ToBridge` | client     | bridge  | 8192 bytes |

Both sides call `CreateClientData` for both areas. Whichever side starts
second gets `ALREADY_CREATED`, which is harmless. Each side requests the area
it reads with `SIMCONNECT_CLIENT_DATA_PERIOD_ON_SET`. Every write sets the
whole 8192 bytes, and each write holds one frame.

## 2. Frames

```
offset size field
0      4    magic        "FSHB"
4      1    version      frame version, 1
5      1    flags        bit 0 ACK; other bits 0 (ignored by readers)
6      2    frag_index   0-based fragment number
8      2    frag_count   fragments in this message (>= 1)
10     2    payload_len  bytes of payload in this frame (<= 8164)
12     4    session      sender's session id, random per start
16     4    seq          sender's frame sequence (data frames), starts at 1
20     4    ack          ACK frames: the seq being acknowledged
24     4    msg_id       sender's message number; fragments share it
28     ...  payload      fragment of the message
```

**Data frames** carry one fragment of a message. A message bigger than 8164
bytes is split into `frag_count` fragments, sent in order.

**ACK frames** (`flags & 1`) have no payload. `ack` is the `seq` of the data
frame being acknowledged. ACK frames don't use up a `seq`.

**Stop-and-wait.** The sender keeps one data frame in flight. It sends the
next one only after the matching ACK arrives. With no ACK after 500 ms it
resends the same frame (same `seq`). After 10 tries it drops the message,
because the peer is probably not running, and moves on to the next. Senders
queue at most 16 messages and drop the oldest when full.

**Receiving.** Every data frame is acknowledged, duplicates included:

- A frame whose `session` differs from the last one seen is a new peer
  session. The receiver resets its sequence and reassembly state.
- A frame whose `seq` equals the last accepted `seq` of the same session is a
  duplicate (its ACK was lost). It is acknowledged again and otherwise
  ignored.
- Fragment 0 starts a message. A fragment with a different `msg_id` or out of
  order discards the partial message. The message is delivered when fragment
  `frag_count - 1` arrives.

Frames with the wrong magic, an unknown version or inconsistent lengths are
ignored and not acknowledged.

## 3. Messages

```
offset size field
0      2    type      message type (below)
2      2    reserved  0
4      ...  records
```

A **record** is:

```
0      2    tag
2      4    length    bytes of value
6      ...  value
```

A **container** record's value is itself a sequence of records.

**Extension rules:**

- Readers skip records with unknown tags, and ignore unknown message types.
  The bridge answers an unknown type with `RESULT` and status `unsupported`.
- A tag never changes meaning. New data gets a new tag.
- A record may be longer than this spec says. Readers take the fields they
  know from the start of the value and ignore the rest.
- Order matters only for repeated records (legs, capabilities). Otherwise
  records may appear in any order.
- Tags `0x1000`–`0x7FFF` are reserved for future avionics data, allocated in
  this document. Tags `0x8000`–`0xFFFF` are for experiments and private use.
  They are never allocated here.

### Message types

| Type | Name             | Direction        | Records |
|-----:|------------------|------------------|---------|
| 1    | `HELLO`          | both             | `PROTOCOL_VERSION`, `SOFTWARE`, `CAPABILITY`* |
| 2    | `ROUTE`          | bridge → client  | `SOURCE`, `ROUTE` |
| 3    | `GET_ROUTE`      | client → bridge  | none |
| 4    | `ROUTE_REQUEST`  | bridge → client  | `REQUEST_ID` |
| 5    | `ROUTE_RESPONSE` | client → bridge  | `REQUEST_ID`, `ROUTE` |
| 6    | `RESULT`         | bridge → client  | `REF_MSG_TYPE`, `STATUS`, `TEXT`, `REQUEST_ID` (when relevant) |
| 7    | `CALC_EXEC`      | client → bridge  | `CALC_CODE`+, `REQUEST_ID`, `CALC_KIND` |
| 8    | `CALC_RESULT`    | bridge → client  | `REQUEST_ID`, `STATUS`, `CALC_NUMBER` or `CALC_STRING` |
| 9    | `WATCH_SET`      | client → bridge  | `WATCH`* |
| 10   | `WATCH_CLEAR`    | client → bridge  | none |
| 11   | `WATCH_VALUES`   | bridge → client  | `WATCH_VALUE`* |

- The bridge sends `HELLO` when it starts and in reply to a client `HELLO`. A
  client sends `HELLO` when it connects and never replies to the bridge's
  `HELLO`, so the two can't loop. When a client receives a bridge `HELLO` it
  should re-sync, for example with `GET_ROUTE`.
- `GET_ROUTE`: the bridge replies with `ROUTE` (`SOURCE` = 2), or with
  `RESULT` status `no route` when the EFB has none.
- `ROUTE_REQUEST`: the player pressed "Sync Route From Avionics". The client
  may answer once with `ROUTE_RESPONSE`. The bridge answers each request ID
  at most once and forgets requests after 60 s. Answering is optional: the
  aircraft's own avionics may answer the same request, and the EFB expects
  only one answer, so the client should answer only when it is the navigator
  the player means.

Capabilities in bridge `HELLO` (version 1): `route.efb.get`,
`route.efb.broadcast`, `route.efb.request`, `calc.exec` (`CALC_EXEC`),
`calc.watch` (`WATCH_SET`, `WATCH_CLEAR`).

### Calculator code

The code is gauge RPN, as in the SDK's "Reverse Polish Notation" page, for
example `(L:XMLVAR_Baro1_Mode)`, `1 (>H:AS1000_PFD_SOFTKEYS_1)` or
`(A:INDICATED ALTITUDE, feet)`. The bridge passes it to
`execute_calculator_code` unchanged. Code is at most 1024 bytes; longer code
is refused.

- `CALC_EXEC` runs each `CALC_CODE` record in order, in one sim frame. Use
  several records to send a burst of events (a knob turned fast) as one
  message.
  - Without `REQUEST_ID` the bridge does not reply, even on error. This is
    the form for events.
  - With `REQUEST_ID` the bridge replies once with `CALC_RESULT`. `CALC_KIND`
    says which result of the last code to return: 0 none, 1 number (the
    default), 2 string. `STATUS` is 0 ok, or 1 error when
    `execute_calculator_code` failed for any of the codes.
- `WATCH_SET` adds or replaces watches. Each `WATCH` container holds
  `WATCH_ID` (chosen by the client), `CALC_CODE`, `CALC_KIND` (1 number,
  the default, or 2 string) and optionally `WATCH_EPSILON`. A `WATCH` with
  no `CALC_CODE` removes that id. A bridge holds at most 1024 watches; when
  a `WATCH_SET` would go over, the bridge keeps the ones that fit and
  replies `RESULT` status error.
- `WATCH_CLEAR` removes all watches.
- The bridge evaluates every watch every 50 ms. It sends `WATCH_VALUES` with
  one `WATCH_VALUE` (`WATCH_ID` and `CALC_NUMBER` or `CALC_STRING`) for each
  watch whose value changed since it was last sent. A number has changed
  when it differs by more than `WATCH_EPSILON` (default 0: any change). A new
  or replaced watch always sends its first value. The bridge sends
  `WATCH_VALUES` only when it has nothing else queued, so changes collapse
  into the next message instead of piling up, and the latest value always
  arrives.
- Watches belong to the client session. The bridge drops all watches when
  it receives a client `HELLO`. A client sends its watches again each time
  it receives a bridge `HELLO`, which also covers a restart of the bridge.

### Generic records (`0x00xx`)

| Tag    | Name               | Value |
|--------|--------------------|-------|
| 0x0001 | `REQUEST_ID`       | int64 |
| 0x0002 | `SOURCE`           | uint8: 1 EFB broadcast ("Send Route To Avionics"), 2 EFB query (`GET_ROUTE`) |
| 0x0003 | `STATUS`           | uint8: 0 ok, 1 error, 2 unsupported, 3 no route, 4 unknown request |
| 0x0004 | `TEXT`             | string |
| 0x0005 | `PROTOCOL_VERSION` | uint16 (1) |
| 0x0006 | `SOFTWARE`         | string, e.g. `fshub-bridge 0.1.0` |
| 0x0007 | `CAPABILITY`       | string, repeatable |
| 0x0008 | `REF_MSG_TYPE`     | uint16: the message type a `RESULT` answers |
| 0x0009 | `ROUTE`            | container: route records |

### Route records (`0x01xx`, inside `ROUTE`)

These follow `FsPlannedRoute`, but use plain values that any avionics can
use. Absent records mean "none".

| Tag    | Name            | Value |
|--------|-----------------|-------|
| 0x0101 | `DEP_AIRPORT`   | icao |
| 0x0102 | `DEP_RUNWAY`    | runway string |
| 0x0103 | `DEP_PROC`      | string: SID name |
| 0x0104 | `DEP_TRANS`     | string: SID en route transition |
| 0x0105 | `DEP_PATTERN`   | pattern |
| 0x0106 | `DST_AIRPORT`   | icao |
| 0x0107 | `DST_RUNWAY`    | runway string |
| 0x0108 | `ARR_PROC`      | string: STAR name |
| 0x0109 | `ARR_TRANS`     | string: STAR en route transition |
| 0x010A | `APPROACH`      | container: approach records |
| 0x010B | `APP_TRANS`     | string: approach transition |
| 0x010C | `APP_PATTERN`   | pattern |
| 0x010D | `CRUISE_ALT`    | altitude |
| 0x010E | `RULES`         | uint8: 0 IFR, 1 VFR |
| 0x010F | `LEG`           | container: leg records; repeated, in route order |

Approach records (inside `APPROACH`):

| Tag    | Name         | Value |
|--------|--------------|-------|
| 0x0111 | `APP_TYPE`   | uint8: 0 none, 1 GPS, 2 VOR, 3 NDB, 4 ILS, 5 LOC, 6 SDF, 7 LDA, 8 VOR/DME, 9 NDB/DME, 10 RNAV, 11 LOC back course |
| 0x0112 | `APP_RUNWAY` | runway string |
| 0x0113 | `APP_SUFFIX` | string, one letter |

### Leg records (`0x02xx`, inside `LEG`)

| Tag    | Name       | Value |
|--------|------------|-------|
| 0x0201 | `LEG_KIND` | uint8: 0 fix (facility), 1 lat/lon, 2 point/bearing/distance |
| 0x0202 | `FIX`      | icao: the leg terminator (kind 0) |
| 0x0203 | `VIA`      | string: airway this fix is reached by (this leg is the airway exit; the airway legs between are not listed) |
| 0x0204 | `NAME`     | string: human-readable name (user waypoints, POIs) |
| 0x0205 | `ALT`      | altitude: target altitude at this leg |
| 0x0206 | `LATLON`   | float64 lat, float64 lon, degrees (kind 1) |
| 0x0207 | `PBD_REF`  | icao: reference facility (kind 2) |
| 0x0208 | `PBD`      | float64 bearing (degrees true), float64 distance (NM) (kind 2) |

### Calculator records (`0x10xx`)

| Tag    | Name            | Value |
|--------|-----------------|-------|
| 0x1001 | `CALC_CODE`     | string: gauge RPN; repeatable in `CALC_EXEC` |
| 0x1002 | `CALC_KIND`     | uint8: 0 none, 1 number, 2 string |
| 0x1003 | `CALC_NUMBER`   | float64 |
| 0x1004 | `CALC_STRING`   | string, at most 255 bytes; may be empty (length 0) |
| 0x1005 | `WATCH`         | container: `WATCH_ID`, `CALC_CODE`, `CALC_KIND`, `WATCH_EPSILON` |
| 0x1006 | `WATCH_ID`      | uint32 |
| 0x1007 | `WATCH_VALUE`   | container: `WATCH_ID`, `CALC_NUMBER` or `CALC_STRING` |
| 0x1008 | `WATCH_EPSILON` | float64: smallest change of a number that is sent |

### Value encodings

- **icao** (19 bytes): `type` (1 byte: 0 none, `A` airport, `V` VOR, `N`
  NDB, `W` waypoint, `R` runway, `U` user), `region` (2 bytes), `airport` (8
  bytes), `ident` (8 bytes). Text fields are padded with NUL bytes. This is
  `FsRouteIcao` without the C terminators.
- **runway string**: `""` none; `"1"`–`"36"` with a leading zero below 10
  (`"04"`), optionally followed by one designator `L`, `R`, `C`, `W`
  (water), `A` or `B`; or a compass name for water/heliport runways: `N`,
  `NE`, `E`, `SE`, `S`, `SW`, `W`, `NW`.
- **altitude** (5 bytes): uint8 kind (0 none, 1 feet, 2 flight level), int32
  value (feet, or the flight level number, e.g. 350).
- **pattern** (13 bytes): int32 pattern, uint8 left traffic (1/0), float32
  distance, float32 altitude. Pattern numbers are those of `FsVisualPattern`.
  Departure: 1 straight out, 2 single turn, 3 turn into downwind, 4 overhead,
  5 initial climb, 6 direct to downwind, 7 direct to base, 8 base into
  circuit. Approach: 1 downwind inside, 2 downwind, 3 close side 45, 4 far
  side 45, 5 direct to base, 6 straight in, 7 long final, 8 teardrop, 9
  reverse teardrop.

## Adding a feature

1. Choose a capability string, and advertise it in the bridge `HELLO`.
2. Add message types and tags here: tags from `0x1000`, or a new range for a
   new container.
3. Implement them in `wasm/src` and in the Go package `msfs/bridge`.
   Clients check the capability before using the feature.
