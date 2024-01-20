# irai/fshub/simconnect

Package simconnect is a pure go implementation of the simconnect protocol. It allows native go connection to Microsoft Flight Simulator 2020 using TCP. 

The library does not use the simconnect.dll.

Simconnect is a client server messaging protocol. That is, the client send messages to the simulator using one of the various api functions and the client receive messages from the simulator via the GetNextDispatch function. 

There is no client side validation when sending messages. Errors, if any, are reported via an exception message from the simulator to the client. For example, the simulator will respond with an exception message when the client sends an invalid variable name.

In go, there is no need to have a call back function as the client can simply use a goroutine to process GetNextDispatch() in a loop.


Basic usage 

```
  import "github.com/irai/fshub/simconnect"
  // ...

  h, err := simconnect.Open("client_name", simconnect.DefaultAddr)
  // error checking removed for brevity

  // request plane latitude everytime it changes
  groupID := h.NewDefineID()
  rid := h.NewRequestID()
  h.AddToDataDefinition(groupID, "Plane Latitude", "degrees", simconnect.FLOAT64, 0, simconnect.UNUSED)
  h.RequestDataOnSimObject(rid, groupID, simconnect.OBJECT_ID_USER, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, simconnect.DATA_REQUEST_FLAG_CHANGED, 0, 0, 0)

  // loop reading messages from flight connect
  go func() {
    b := make([]byte, 1024*10)
    for {
      msg, err := h.GetNextDispatch(b)
      fmt.Println("got message", msg)
    }
  }()
```

For a working demo, see the example application.

## Credits

The go version was inspired by the typescript implementation by Even Rognlien and the java implementation by Marko Harjula:

https://github.com/EvenAR/node-simconnect

https://github.com/mharj/jsimconnect


## Connecting from another computer
As a native go library, you are able to connect directly to FlightSimulator from another computer or Raspberry PI. 
You will need to enable the TCP port 500 on the Flight Simulator PC and update the Windows Firewall to let traffic through.

### enabling TCP connections
To enable the TCP port, add the local IP address to the SimConnect.xml file.  This file would go in the roaming folder for Microsoft Flight Simulator, 
which will be different depending on which source installed Microsoft Flight Simulator:

     Microsoft Store:
        C:\Users\<user_name>\AppData\Local\Packages\Microsoft.FlightSimulator_8wekyb3d8bbwe\LocalCache\

     Steam:
        C:\Users\<user_name>\AppData\Roaming\Microsoft Flight Simulator\

Add the IPv4 entry that matches your host IP address. Optionally, you can also add an IPv6 entry but this is not required for most users. Note that
this is a static port and you will need to update the file if your PC changes IP address. 

Example:
    
```
<SimBase.Document Type="SimConnect" version="1,0">
    <Descr>SimConnect Server Configuration</Descr>
    <Filename>SimConnect.xml</Filename>
    <SimConnect.Comm>
        <Disabled>False</Disabled>
        <Descr>Static IP4 port</Descr>
        <Protocol>IPv4</Protocol>
        <Scope>local</Scope>
        <Address>YOUR_IP_ADDRESS</Address>
        <Port>500</Port>
        <MaxClients>64</MaxClients>
        <MaxRecvSize>41088</MaxRecvSize>
    </SimConnect.Comm>
    <SimConnect.Comm>
        <Disabled>False</Disabled>
        <Descr>Static IP6 port</Descr>
        <Protocol>IPv6</Protocol>
        <Scope>local</Scope>
        <Port>501</Port>
        <MaxClients>64</MaxClients>
        <MaxRecvSize>41088</MaxRecvSize>
    </SimConnect.Comm>
</SimBase.Document>
```

reference:  https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/SimConnect_XML_Definition.htm

### update windows firewall 

Update windows firewall to allow incoming traffic on tcp port 500.


