# MCP endpoint for code agents

The gateway serves a [Model Context Protocol](https://modelcontextprotocol.io)
endpoint at `/mcp` on its web server (port 8600). A code agent (Claude Code,
an IDE agent) uses it to look at the hub, read the bus, drive panels and
change the simulator. It is useful while developing fshub: an agent can
open a GTN, press its keys, look at the screen and read the labels it
publishes, without a person clicking.

## Connecting

On the FS host, with fshub running:

```powershell
claude mcp add --transport http fshub http://localhost:8600/mcp
```

From another computer, use the gateway's LAN address. Any instance works:
an instance that is not the gateway redirects (307) to the gateway's
`/mcp`. With no gateway on the bus (no simulator, demo aircraft off), the
instance serves the endpoint itself, so the hub can still be inspected and
the demo aircraft turned on.

Nothing needs to be turned on. The endpoint is part of the web server, and
it has no settings.

## Tools

| Tool | What it does |
|---|---|
| `hub_status` | This instance, the gateway, other instances, the simulator (`SIM_INFO`), the demo aircraft, and the panel types that can be started. |
| `list_panels` | Every panel on the bus: name, address, type, host, roles, capabilities, published labels, accepted commands. |
| `read_labels` | Latest values of labels, decoded to JSON, per producer, with status and age. |
| `panel_screen` | A PNG of a panel's screen, on any instance. |
| `panel_input` | `KEY`, `KNOB`, `TOUCH`, `TOUCH_HOLD` or `DRAG` to a panel; optionally the screen after it. |
| `sim_set` | `SIM_SET` / `SIM_INC` by sim-variable name. |
| `sys_set` | `SYS_SET` / `SYS_INC` by system name (the aircraft profile maps it). |
| `sim_calc` | `SIM_CALC`: run or evaluate calculator code (MSFS with the fshub bridge). |
| `move_aircraft` | `SIM_POSITION`. With a GFC 600 running, its AP then engages in HDG and ALT at the new heading and altitude. |
| `pause_sim` | `SIM_PAUSE`. |
| `sim_failure` | `SIM_FAILURE`. |
| `fail_label` | `FAIL`: force a panel's label status, as the instructor station does. |
| `enable_panel` | Turn a panel type on or off on the gateway, as its switch in the fshub window does. |
| `demo_aircraft` | Turn the demo aircraft on or off. |

Read-only tools are marked so (`readOnlyHint`), so a client can run them
without asking.

## How it fits the architecture

- The endpoint is a panel on the bus, `fshub.mcp` (`MCP#n`, role `agent`).
  It is added the first time a tool needs the bus, so the Status
  page of the settings shows that an agent is connected, and every command carries its address.
- It reaches panels and the simulator only through its `Port`: commands to
  the sim panel and to the target panel. Only the sim panel writes to the
  simulator.
- Like the instructor station, it is not a unit of any system. Its
  `SIM_SET` passes the sim panel's gate, and the units of that system
  follow the simulator's read-back.
- Labels are produced on demand. `read_labels` first looks at what this
  instance has; a label nobody wanted yet is asked for through the agent
  panel, and the tool waits up to 1.5 s for it. Once asked for, the agent
  panel keeps wanting that label until fshub restarts.
- Screens of panels on this instance are drawn here. Others are fetched
  from their instance's `/addr/<address>/screen.png`, as mirrors do.

## Transport

Streamable HTTP, protocol versions 2025-11-25, 2025-06-18 and 2025-03-26
(`app/mcp`). Each POST gets one `application/json` answer. There is no event
stream (GET answers 405) and no session. Batches are accepted.

## Security

The endpoint has no password: anyone on the LAN who
can open port 8600 can use it. It refuses requests whose `Origin` header is
another site, so a web page in the user's browser can't drive the
simulator. The tools that write act on the user's real simulator; the
server's instructions ask the agent to say what it is about to change.
