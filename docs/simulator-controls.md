# Simulator controls

What a panel can change in each simulator with SIM_SET (set), SIM_INC
(step) and SIM_SET_STRING (text). Anything else is answered UNSUPPORTED,
and nothing is sent to the simulator.

This file is written from the code. Don't edit it. Change msfs/actions.go,
xplane/actions.go or panels/sim/demo, set UPDATE_SUPPORT=1 and run
"go test ./panels/sim -run TestSupportTable".

A control listed here is sent to the simulator. The aircraft may still
ignore it, and the table does not say it was tried in the simulator.

| Variable | MSFS | X-Plane | Demo aircraft |
|---|---|---|---|
| `HEADING_BUG` | set, step | set, step | set, step |
| `PRESSURE_ALTITUDE` | step | step | step |
| `BARO_SETTING_MB` | set | set | set |
| `NAV_OBS` | set | set | set, step |
| `NAV_SOURCE` | set | set | set |
| `MASTER_BATTERY` | set | set | no |
| `ALTERNATOR` | set | set | no |
| `STROBE_LIGHTS` | set | set | no |
| `LANDING_LIGHTS` | set | set | no |
| `TAXI_LIGHTS` | set | set | no |
| `BEACON_LIGHTS` | set | set | no |
| `NAV_LIGHTS` | set | set | no |
| `AP_MASTER` | set | set | set |
| `AP_HEADING_HOLD` | set | set | set |
| `AP_ALTITUDE_HOLD` | set | set | set |
| `AP_VERTICAL_SPEED_HOLD` | set | set | set |
| `AP_NAV_HOLD` | set | set | set |
| `AP_FLIGHT_DIR_HOLD` | set | set | no |
| `AP_APPROACH_HOLD` | set | set | no |
| `AP_FLC_HOLD` | set | set | set |
| `AP_VERTICAL_SPEED` | set, step | set, step | set, step |
| `AP_ALTITUDE` | set, step | set, step | set, step |
| `AP_HEADING_ARM` | no | no | no |
| `AP_NAV_ARM` | no | no | no |
| `AP_APPROACH_ARM` | no | no | no |
| `AP_ALTITUDE_ARM` | no | no | no |
| `AP_VS_ARM` | no | no | no |
| `AP_FLC_ARM` | no | no | no |
| `FLAPS` | set | set | no |
| `SPOILERS` | set | set | no |
| `ELEVATOR_TRIM` | step | step | no |
| `PITOT_HEAT` | set | set | no |
| `PARKING_BRAKE` | set | set | no |
| `LANDING_GEAR_DOWN` | set | set | no |
| `FUEL_PUMP` | set | set | no |
| `FUEL_SHUTOFF_VALVE` | set | set | no |
| `FUEL_TANK_SELECTOR` | set | set | no |
| `THROTTLE` | set | set | set |
| `MIXTURE` | set | set | no |
| `PROPELLER_PITCH` | set | set | no |
| `REVERSE_THRUST` | set | set | no |
| `MAGNETO_BOTH` | set | set | no |
| `MAGNETO_RIGHT` | set | set | no |
| `MAGNETO_LEFT` | set | set | no |
| `CARB_HEAT` | set | set | no |
| `COM_RADIO_ACTIVE_TOGGLE` | set | set | set |
| `COM_RADIO_STANDBY_SWAP` | set | set | set |
| `COM_RADIO_FREQ_WHOLE` | step | step | step |
| `COM_RADIO_FREQ_FRACT` | step | step | step |
| `NAV_RADIO_ACTIVE_TOGGLE` | set | set | no |
| `NAV_RADIO_STANDBY_SWAP` | set | set | set |
| `NAV_RADIO_FREQ_WHOLE` | step | step | no |
| `NAV_RADIO_FREQ_FRACT` | step | step | no |
| `TRANSPONDER_DIGIT_1` | step | step | no |
| `TRANSPONDER_DIGIT_2` | step | step | no |
| `TRANSPONDER_DIGIT_3` | step | step | no |
| `TRANSPONDER_DIGIT_4` | step | step | no |
| `TRANSPONDER_STATE` | text | text | text |
| `TRANSPONDER` | set | set | set |
| `TRANSPONDER_IDENT` | set | set | set |
| `COM_RADIO_STANDBY_SET` | set | set | set |
| `AP_AIRSPEED` | set, step | set, step | set, step |
| `NAV_RADIO_STANDBY_SET` | set | set | set |

The AP_*_ARM variables are states to read, not controls.

MASTER_BATTERY and ALTERNATOR: the index is the battery or alternator; 0
is the first.

MAGNETO_BOTH, MAGNETO_LEFT and MAGNETO_RIGHT are the positions of a
magneto switch. 1 turns the switch to that position and 0 turns it to off.
The index is the engine, 1 to 4; 0 is every engine.
