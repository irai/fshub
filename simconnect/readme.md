

# Connecting from another computer
As a native go library, you are able to connect directly to FlightSimulator from another computer or Raspberry PI. 
You will need to enable the TCP port 500 on the Flight Simulator PC and update the Windows Firewall to let traffic through.

## enabling TCP connections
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

## update windows firewall 

Update windows firewall to allow incoming traffic on tcp port 500.


