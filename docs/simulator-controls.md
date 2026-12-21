# Simulator controls

What a panel can change in each simulator with SIM_SET (set), SIM_INC
(step) and SIM_SET_STRING (text). Anything else is answered UNSUPPORTED,
and nothing is sent to the simulator.

This file is written from the code. Don't edit it. Change msfs/actions.go
or xplane/actions.go, set UPDATE_SUPPORT=1 and run
"go test ./panels/sim -run TestSupportTable".

A control listed here is sent to the simulator. The aircraft may still
ignore it, and the table does not say it was tried in the simulator.

| Variable | MSFS | X-Plane |
|---|---|---|
| `HEADING_BUG` | set, step | set, step |
| `PRESSURE_ALTITUDE` | step | step |
| `BARO_SETTING_MB` | set | set |
| `NAV_OBS` | set | set |
| `NAV_SOURCE` | set | set |
| `MASTER_BATTERY` | set | set |
| `ALTERNATOR` | set | set |
| `STROBE_LIGHTS` | set | set |
| `LANDING_LIGHTS` | set | set |
| `TAXI_LIGHTS` | set | set |
| `BEACON_LIGHTS` | set | set |
| `NAV_LIGHTS` | set | set |
| `AP_MASTER` | set | set |
| `AP_HEADING_HOLD` | set | set |
| `AP_ALTITUDE_HOLD` | set | set |
| `AP_VERTICAL_SPEED_HOLD` | set | set |
| `AP_NAV_HOLD` | set | set |
| `AP_FLIGHT_DIR_HOLD` | set | set |
| `AP_APPROACH_HOLD` | set | set |
| `AP_FLC_HOLD` | set | set |
| `AP_VERTICAL_SPEED` | set, step | set, step |
| `AP_ALTITUDE` | set, step | set, step |
| `AP_HEADING_ARM` | no | no |
| `AP_NAV_ARM` | no | no |
| `AP_APPROACH_ARM` | no | no |
| `AP_ALTITUDE_ARM` | no | no |
| `AP_VS_ARM` | no | no |
| `AP_FLC_ARM` | no | no |
| `FLAPS` | set | set |
| `SPOILERS` | set | set |
| `ELEVATOR_TRIM` | step | step |
| `PITOT_HEAT` | set | set |
| `PARKING_BRAKE` | set | set |
| `LANDING_GEAR_DOWN` | set | set |
| `FUEL_PUMP` | set | set |
| `FUEL_SHUTOFF_VALVE` | set | set |
| `FUEL_TANK_SELECTOR` | set | set |
| `THROTTLE` | set | set |
| `MIXTURE` | set | set |
| `PROPELLER_PITCH` | set | set |
| `REVERSE_THRUST` | set | set |
| `MAGNETO_BOTH` | set | set |
| `MAGNETO_RIGHT` | set | set |
| `MAGNETO_LEFT` | set | set |
| `CARB_HEAT` | set | set |
| `COM_RADIO_ACTIVE_TOGGLE` | set | set |
| `COM_RADIO_STANDBY_SWAP` | set | set |
| `COM_RADIO_FREQ_WHOLE` | step | step |
| `COM_RADIO_FREQ_FRACT` | step | step |
| `NAV_RADIO_ACTIVE_TOGGLE` | set | set |
| `NAV_RADIO_STANDBY_SWAP` | set | set |
| `NAV_RADIO_FREQ_WHOLE` | step | step |
| `NAV_RADIO_FREQ_FRACT` | step | step |
| `TRANSPONDER_DIGIT_1` | step | step |
| `TRANSPONDER_DIGIT_2` | step | step |
| `TRANSPONDER_DIGIT_3` | step | step |
| `TRANSPONDER_DIGIT_4` | step | step |
| `TRANSPONDER_STATE` | text | text |
| `TRANSPONDER` | set | set |
| `TRANSPONDER_IDENT` | set | set |
| `COM_RADIO_STANDBY_SET` | set | set |
| `AP_AIRSPEED` | set, step | set, step |
| `NAV_RADIO_STANDBY_SET` | set | set |

The AP_*_ARM variables are states to read, not controls.

MASTER_BATTERY and ALTERNATOR: the index is the battery or alternator; 0
is the first.

MAGNETO_BOTH, MAGNETO_LEFT and MAGNETO_RIGHT are the positions of a
magneto switch. 1 turns the switch to that position and 0 turns it to off.
The index is the engine, 1 to 4; 0 is every engine.
