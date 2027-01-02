# Changelog

## 3.23.43

- **Sleep no longer shows up as a long freeze in the log.** After the PC woke from sleep, NetMerge's log said it had been held up for hours, as if it had frozen the whole night. That made real hold-ups harder to spot in diagnostics. The time the PC slept is no longer counted as a hold-up; a real one after waking is still written down.

## 3.23.42

- **Voice no longer cuts out when someone shares their screen in a call.** A call's packets arriving through NetMerge waited in a small buffer (about 64 KB, Windows' default) until NetMerge passed them on. A shared screen arrives in bursts of hundreds of packets within a few milliseconds; what did not fit was dropped, and because Teams sends voice and the shared screen together, the voice cut out too. The buffer is now 4 MB. In a test, a burst of 150 packets lost 58 of them before and none now.

## 3.23.41

- **Calls no longer switch lines every few minutes.** Between calls, NetMerge keeps call apps (Teams, Zoom and others) on the steadier line. After 3.23.40, one slow moment on a line could still count against it for about 5 minutes. Calls then moved to the other line and came back a few minutes later, several times an hour. Now one slow moment only counts for a short while. A line that stalls again and again still loses calls, and calls already running are not affected.

## 3.23.40

- **One short stall no longer moves the line for calls.** Between calls, NetMerge keeps call apps on the steadier line. A single slow check on a line counted against it for a minute and a half, but calls moved after only 30 seconds, so each brief stall sent calls to the other line and back again soon after, a few times an hour. Now a line has to stay better for longer than one stall counts, so only a line that keeps stalling loses calls. Calls already running were not affected.

## 3.23.39

- **Calls are no longer set up again every 20 seconds.** Since 3.23.32, a call's connection that got no reply for 10 seconds was treated as lost and routed again, to move calls off a line whose internet had died. But a call's relay often answers only every 20 seconds or so, and a muted person sends almost nothing, so during a whole Teams call its connections were set up again every 20 seconds, with a short wait each time. Now this happens only when NetMerge has found the line without internet, or after a full minute without any reply.
- **Audio-only calls count as calls.** NetMerge treated a call app as in a call only above about 160 kbit/s, which is a video call. An audio call (about 80 kbit/s) was missed, so NetMerge did not keep other traffic away from the call's line. It now counts from about 50 kbit/s.

## 3.23.38

- **The line for calls no longer flips back and forth.** 3.23.37 judged each line by its last check alone, and one check's response time swings by tens of milliseconds, so between calls the line for calls switched between LAN and Wi-Fi every 10 seconds. It now uses the average of the recent checks, and a line has to stay clearly better for 30 seconds before calls move to it. Calls already running were not affected, but a new call could start on either line.

## 3.23.37

- **Calls stay on the steadiest line, and prefer the wired one.** NetMerge picks one line for call apps (Teams, Zoom, WhatsApp and others). It moved calls to another line only when that line was twice as good, which almost never happens, so after a restart that happened to pick Wi-Fi on a calm minute, calls stayed on Wi-Fi even when it stalled. Now, between calls, NetMerge moves calls to the steadiest line as soon as it is clearly better. A line that stalled in the last minute and a half counts heavily against it, and Wi-Fi gets a small handicap, because a Wi-Fi adapter can lose call packets that NetMerge's checks do not see.
- **A call on a line that keeps stalling moves to a steady one.** During a call, NetMerge keeps the call where it is, because moving makes it reconnect. But when the call's line stalls at least twice in a minute and a half while the other line has not stalled at all, NetMerge moves the call: it freezes for a moment and reconnects on the steady line. This happens at most once every 5 minutes.

## 3.23.36

- **NetMerge tells you when your own rule keeps a call on an unsteady line.** NetMerge keeps call apps (Teams, Zoom, WhatsApp and others) on your steadiest line by itself. A rule of yours for such an app, such as "Teams: only Wi-Fi", comes first, so NetMerge kept the call there even while that line's response time jumped to over a second and Teams said your network was weak, although your other line was steady. Now, during a call, when the rule's line has stalled at least twice in a minute and a half and another line has not stalled at all, NetMerge shows a pop-up near the clock and a message on Overview with two buttons: **Let NetMerge choose** removes your rule, so NetMerge keeps the app on the steadiest line from then on; **Keep** keeps your rule, and NetMerge does not ask about it again. It asks at most once per call, and says nothing while NetMerge chooses the line itself.
- **The Apps page says when a rule turns call protection off.** Under a rule that puts a call app on one line, a note now explains that NetMerge keeps calls on that line even when it is unsteady.
- **Clicking a pop-up near the clock opens NetMerge's window.**

## 3.23.35

- **No false error when changing lines while merging is off.** Switching a line off in the settings while merging was stopped made NetMerge try to move open connections through the stopped merger and note a failure in its log. With merging off there is nothing to move, so it no longer tries.

## 3.23.34

- **Speeds keep updating on a busy PC.** Once a second NetMerge reads how much each line has carried. It asked Windows for every network interface on the PC, often 50 or more (including hidden ones for VPNs, Bluetooth and virtual machines), and when the PC was very busy that one question could take from 2 to 17 seconds. Meanwhile the speeds on screen stood still. NetMerge now asks only about the lines it uses.

## 3.23.33

- **Better information when a line stays down.** When NetMerge leaves a line out because it is not reaching the internet, its log now notes where the check stops (finding the website, connecting, or waiting for an answer) and whether the line's own router answers. That tells a weak or stuck Wi-Fi apart from a router that has lost its internet, so we can fix line problems faster. No website names or addresses are written down.

## 3.23.32

- **A copy to another PC no longer throws off how lines are shared.** NetMerge learns how fast each line is from what it carries. It counted everything on the network adapter, including copies to another PC or a NAS, casting to a TV, and phones on your home network. One minute of copying could make a line look like 880 Mbit/s, and that line then got nearly every new connection for an hour. NetMerge now learns only from internet traffic.
- **Sites kept on one line stay on one line.** Sites with short names, such as hbl.com, ubl.com.pk or x.com, could have their different addresses (www., secure., api.) sent over different lines, even when you had asked to keep the site on one line. That can sign you out of a bank. All names of a site now stay together.
- **A line coming back no longer moves all your sites.** When a line dropped out or came back, nearly every site kept on one line moved to another line at once, which could sign you out of several sites together. Now only the sites that belong on that line move.
- **Websites open at once when your main line is down.** When the line Windows uses by default had no internet, every new website first waited for its router to answer (or got the router's own "no internet" page), although your other line worked. While that line is down, NetMerge now looks up website names, and sends the traffic that normally leaves by it, through a line that works. It goes back to normal as soon as the line is back.
- **Calls and games move off a line that died.** A call or game kept sending on a line whose internet had gone, because sending on a dead line does not fail; it only stopped when the app gave up. NetMerge now moves it to a working line after 10 seconds without any reply.
- **Router names work with NetMerge's own DNS.** With the built-in DNS on, names that only your router knows (such as router.lan or nas.local) were asked of public DNS servers, which do not know them. They now go to your router.
- **Each line uses its own provider's answers.** With the built-in DNS on, the address found for a website through one line was used on every line. A provider often points to a server inside its own network (a video cache, for example), which can be slow or closed to the other provider's line. Each line now keeps its own answers.
- **Fewer connections that hang after a quiet minute.** When an app opened a new connection from a port it had just used for one that finished, NetMerge could mix the two up and drop the new one after a minute without traffic (a chat or a mail client waiting for new mail). Each new connection now gets its own entry.

## 3.23.31

- **Clicking NetMerge's icon near the clock opens its window again.** If NetMerge's window is already open, clicking the icon brings it to the front instead of opening a second one. To find it, NetMerge looked for any window whose title starts with "NetMerge" in a program built on Chrome. Many programs are built that way (the Claude app, Teams, Visual Studio Code), so a window from one of them that happened to be titled "NetMerge…" was brought up instead, and NetMerge's own window never opened. NetMerge now only brings up its own window, in Edge or Chrome.

## 3.23.30

- **A line with no internet is left out, even when its network still sees traffic.** NetMerge forgave a failed internet check when the line's network adapter was busy. But the adapter also counts traffic on your home network, a phone you share your internet with, and apps that keep retrying a dead line, so a line without internet could stay in the merge and keep getting new connections. Only internet traffic that really arrives on the line now counts.
- **A dead line no longer makes your other line look dead.** Windows asks one line's router to look up website names. A router whose internet is down often answers every name with its own address, and NetMerge used that answer to check your other line too, so a working Wi-Fi could be marked "no internet" or "needs sign-in". Each line now checks the internet with answers that really lead to the internet.
- **A line that flickers stays out until it is steady.** A line that came back for a moment rejoined at once and dropped again half a minute later, each time cutting what was running on it. It now has to answer 3 checks in a row (about 10 seconds) before it rejoins.
- **The fix for slow lines in 3.23.29 no longer blames the wrong line.** It could call both lines slow at once (when each is fastest to its own provider's servers), and an idle connection could make a fast line look slow. Now only connections that are moving data count, the slowness has to last 5 of 8 seconds, and a line that is the fastest for some other download is never called slow.
- **"You're offline" when nothing works.** When none of your lines reaches the internet, Overview now says so, the sidebar dot turns red, and the panel no longer says "Merging on" in green. The panel's label now says how things are: Working, Needs attention, Problem or Offline.
- **A line that needs a sign-in page says so.** Overview named it as "no internet". It now says the line needs you to sign in (hotel, café or office Wi-Fi), and how.
- **Overview fits half-screen and narrow windows.** At about 1000 pixels wide or less, the figures overlapped, and on a narrow window the combined speed disappeared. The panel now stacks properly.

## 3.23.29

- **A line that has become slow no longer holds back big downloads.** NetMerge remembers how fast each line can go, and forgot that only very slowly. When a line became much slower than usual (for example a weak Wi-Fi evening), NetMerge kept giving it the share of a big download it earned on a good day, and those pieces of the download crawled. On one PC, Wi-Fi kept 3 of a download's 8 connections at 0.2 Mbit/s each while LAN's carried 4 to 6 Mbit/s each. Now, when a line's connections to a server carry far less than another line's connections to the same server, NetMerge lowers that line's speed within about a minute and moves the download's new connections to the faster line. The slow line keeps a small share, so it is used again as soon as it is fast again.

## 3.23.28

- **Proxy sharing works again soon after an update.** Right after NetMerge updated itself, Windows Firewall could refuse to open the proxy-sharing port for a moment, and NetMerge only tried again the next time your connections changed, which could be hours later. Until then your phone or tablet could not use the proxy. NetMerge now tries again by itself within a minute.

## 3.23.27

- **Updates now install by themselves.** Until now a new version only installed when you clicked **Update now**, so if NetMerge starts with Windows and you rarely open its window, you could miss many fixes. When an update is out, NetMerge now installs it at a quiet moment: when little is being downloaded and no call is going on. It restarts in a few seconds without opening its window, and merging stays on or off as it was. Updates are still checked against their published fingerprint before they install. If you would rather choose when to update, turn off **Install updates by itself** in Settings, under Updates and backup.
- **Merging stays as you left it after any update.** Before, merging after an update depended on "Merge on launch", so it could come on after you had switched it off, or stay off after you had switched it on.

## 3.23.26

- **A line that is down no longer shows a share of new connections.** When only one line works, NetMerge already sends every connection to it, but the line that was down kept showing its old share (for example 75%). It now shows the working line with all of them. 3.23.25 meant to fix this but did not.

## 3.23.25

- **See when each line was down, and for how long.** A new **Activity › Outages** page lists every time a line lost its internet or was unplugged in the last 30 days: when it started, when it came back, how long it lasted and what happened. It also shows each line's total downtime for the last 24 hours, 7 days and 30 days, and how much of the last week it was up. When every line was down at once, so you had no internet at all, that shows too. If NetMerge was closed while a line was down, the outage says "or later", because NetMerge cannot know when the line came back.
- **A line that is down says for how long.** On **Overview**, a line without internet now shows "No internet for 1 h 16 min" instead of just "No internet".
- **Reliability on the Connections page.** Each line shows how much of the last week it was up and its last outage. Click it to see all its outages.
- **No old numbers on a line that is down.** A line without internet still showed its last response time from before it went down, a quality such as "Fair", and a small share of traffic (that traffic was the router and Windows, not the internet). It now shows "—" for all three.
- **When only one line works, it gets every new connection straight away.** When the other lines are down, some new connections were still sent to a line that was down first, and waited for it to fail before they used the working one. The line that was down also kept showing a share of new connections. Now every new connection goes straight to the working line.

## 3.23.24

- **Sharing your internet with other devices keeps working after an update.** If you share NetMerge with a phone or tablet over your network, NetMerge opens a door for it in Windows Firewall. When NetMerge started, it could try to do that twice at the same moment; Windows then refused both, and the other devices could not connect until you restarted NetMerge or changed a sharing setting. NetMerge now does it once at a time, and tries again if Windows refuses.
- **Better clues about "Sign-in needed".** When a connection seems to show a sign-in page, the diagnostics report (if you have it switched on) now notes what kind of answer came back, such as a page from your own router. This helps us tell a router that is briefly reconnecting from a real hotel or café sign-in page. It never records the web address.

## 3.23.23

- **Data used while the PC sleeps is now counted.** Many laptops stay connected while they sleep and can download a lot, such as Windows updates. NetMerge left that data out of the usage it shows, and out of your data limits. It also left out data used while a very busy PC held NetMerge up for several seconds. Both are now counted. You may see higher numbers than before on such a PC. Usage already recorded does not change.
- **Fewer interruptions on a very busy PC.** When a connection comes or goes, NetMerge passes the new settings to the part of it that carries your internet traffic. If the PC was too busy for that to finish within 4 seconds, NetMerge restarted that part, which cut your open connections and could leave merging off for a few minutes. It now waits up to 20 seconds before it does that.

## 3.23.22

- **Merging no longer stays off after a connection drops for a moment.** On a very busy PC, NetMerge sometimes has to restart the part of it that carries your internet traffic. If your only connection happened to drop at that same moment (for example Wi-Fi reconnecting), merging was turned off and stayed off, even after the connection was back. NetMerge now waits for the connection and starts merging again by itself. If you turn merging off yourself, it stays off.
- **Diagnostics reports hold less.** If an update download failed, the report (if you have it switched on) could include the temporary download link in full. The part of a link that can hold a temporary key is now left out.

## 3.23.21

- **NetMerge is no longer pushed aside when the PC is busy.** When NetMerge starts with Windows, Windows gives it a lower priority than your other programs, and the part of NetMerge that carries your internet traffic got the same low priority. On a busy PC, NetMerge could then be left waiting for several seconds: the speeds in the window stopped, and connections could slow down. NetMerge now runs at the same normal priority as your other programs. You do not need to change anything.
- **Better clues if it still stalls.** The diagnostics report (if you have it switched on) now also notes whether Windows started NetMerge with a low priority, and how NetMerge's own memory was doing during a stall. It records only numbers, never the names of programs, websites or files.

## 3.23.20

- **More accurate clues when NetMerge's window stalls.** On PCs with many processors, the note in the diagnostics report (if you have it switched on) about how busy NetMerge was during a stall could say that NetMerge's memory clean-up took far more time than NetMerge used at all. That figure is now correct, so it no longer points us at the wrong cause. Nothing else changes in how NetMerge works.

## 3.23.19

- **USB Wi-Fi adapters are recognised as Wi-Fi.** Some USB Wi-Fi adapters call themselves "WiFi" (without a hyphen), and on Windows in languages other than English the connection has a translated name. NetMerge could then treat such a Wi-Fi as a cable connection: it got the wrong label and could be preferred over a real cable connection. NetMerge now asks Windows what kind of connection each one is, so Wi-Fi and mobile connections are recognised whatever their name.

## 3.23.18

- **Fewer pop-ups when a connection keeps dropping out.** If one of your connections kept losing its internet and getting it back (for example when the router shows its own page while its line is down, or on a weak Wi-Fi), NetMerge could show a "Connection down", "Connection back" or "Sign-in needed" pop-up every few minutes. Each connection now shows at most one of these pop-ups every 10 minutes. NetMerge still leaves out a connection that is not working and brings it back as soon as it works, and the window still shows every change.

## 3.23.17

- **Better clues when NetMerge's window stalls.** On some PCs the speeds in the window sometimes stop for several seconds. When that happens, the diagnostics report (if you have it switched on) now also notes how busy NetMerge, its engine and the PC were at that moment, and how much memory was free. It records only numbers, never the names of programs, websites or files. This tells us what is slowing things down, so we can fix it.
- **Less noise in the log.** If another program keeps NetMerge's empty crash-report file open, NetMerge no longer writes the same warning about it every hour. It now notes it once.

## 3.23.16

- **The speeds and usage in the window no longer freeze while the PC's disk is busy.** Once a minute NetMerge saves how much data each connection has used. On a busy disk that save could take a long time, and while it ran, the speeds and usage in the window stopped updating — sometimes for over a minute. The save now happens in the background, so the numbers keep moving. If NetMerge cannot save the usage, it tries again on the next save.

## 3.23.15

- **Merging no longer fails on PCs where Windows is slow to set it up.** When you turn merging on, Windows creates a network adapter for NetMerge. On some PCs this takes more than 15 seconds, and NetMerge gave up at 15 seconds with "The engine did not respond", even though setup was still going. The next try could then fail too, because the stopped attempt was still closing. NetMerge now keeps waiting while setup is still in progress, for up to a minute, and makes sure a stopped attempt has fully closed before it starts again.
- **Windows and adapter names show correctly on every Windows language.** On Windows in languages other than English, the Windows version and some connection names could show up as garbled characters. They now display correctly.

## 3.23.14

- **A VPN or proxy app's tunnel is no longer merged as an extra connection.** Apps such as Happ, v2rayN, Hiddify or Clash add their own "Tunnel" adapter to Windows. NetMerge took it for a separate internet connection and merged it next to your real cable or Wi-Fi, although everything sent through the tunnel travels over that same real connection anyway. NetMerge now ignores these tunnel adapters, as it already did for other VPNs and virtual adapters, and merges only your real connections.

## 3.23.13

- **"Merge on launch" no longer gives up when the PC starts without internet.** If no connection was there when NetMerge opened, it tried for about two and a half minutes and then stopped trying, so joining Wi-Fi or plugging in a cable later did not start merging until you clicked the switch. NetMerge now waits for a connection and starts merging as soon as one appears. Using the on/off switch yourself still ends the wait.
- **A clearer message when an update cannot be downloaded.** If you press "Update now" just as the internet drops, the window now says GitHub could not be reached and to check your internet connection, instead of showing a technical error.

## 3.23.12

- **One slow website no longer pushes a whole download onto one line.** When a line did not connect to a website within 1.2 seconds and another line did, NetMerge put that line last for *every* new connection for 10 seconds. On a real PC, Chrome's error-report server (a.nel.cloudflare.com) answered slowly on LAN. A download that opened its 8 parts a few seconds later then ran entirely on Wi-Fi, while LAN stood idle for the whole download. Now the line goes last only for that website. The whole line is put last only when 3 different websites fail on it within 10 seconds, which is what a real line problem looks like. A connection that works on the line clears it again.

## 3.23.11

- **Fewer false problems in the log when the network engine stops.** If NetMerge's network engine stopped part-way through answering (for example while Windows was shutting down), NetMerge read the half answer as if it were complete and logged a confusing problem. It now treats a half answer as no answer and simply tries again on the next update.

## 3.23.10

- **The window's numbers keep moving on slow-to-answer PCs.** On some PCs Windows takes seconds to report how many bytes each connection has carried, mostly just after start-up or waking from sleep, and the window's numbers stood still while NetMerge waited. NetMerge asked Windows for these numbers three times every second; it now asks once, so those pauses are much shorter.

## 3.23.9

- **"Update now" installs the newest version.** NetMerge offered the update it found at its last check, even if that was days ago. On one PC that slept for several days with the window open, clicking "Update now" installed a version that was already five days and several releases old. When the last check is more than 30 minutes old, NetMerge now checks again before downloading, so it always installs the newest version. If it cannot reach GitHub at that moment, nothing is installed and the window says so; try again once the internet is back.

## 3.23.8

- **Waking from sleep is always noticed.** If the PC went to sleep at the exact moment NetMerge was updating its numbers, NetMerge missed the wake: it kept old connection checks and did not refresh its network engine, which could leave connections slow or failing after a long sleep. NetMerge now notices the wake in that case too and refreshes once.
- **Clearer diagnostics when the window stops updating.** On one PC the window's numbers sometimes stood still for 30–50 seconds while NetMerge waited for its own settings. When that happens for 2 seconds or more, the log now says where in NetMerge it happened and how long saving the settings file took, so the cause can be found.

## 3.23.7

- **Clearer diagnostics when many connections fail.** On one PC, a line kept failing well over a thousand connections a minute for a whole day while NetMerge's own checks said the line was fine, and the log could not show why. When a minute has 100 or more failed connections, the log now adds one line saying which destination ports failed most, how many programs were involved (and how many failures the busiest one had), and which kind of rule they matched. Program names and websites are still never written to the log or sent in reports.

## 3.23.6

- **The Windows VPN test is removed.** It showed that Windows' own VPN system can't carry merged speed: about 26 Mbps on a machine with over 1,000 Mbps, and about 50 Mbps on a PC with 113 Mbps across two lines. NetMerge is back to exactly how it worked in 3.22.11, always using its own adapter. The setting, the helper app, its build and its tests are gone, and so is the `winvpn-test` pre-release that held the helper.
- **What the test left on a PC is removed once, at start.** On PCs where the test was used, NetMerge takes off the helper app "NetMerge Windows VPN (test)", its "NetMerge" VPN entry, its test certificate and its folder, before merging starts.

## 3.23.5

- **Switching back from the Windows VPN no longer cuts the internet.** NetMerge started its own adapter while the "NetMerge" Windows VPN was still connected. Both use the address 198.18.0.1, and Windows left the adapter unusable: on a real PC nothing worked for 15 minutes, until the setting was switched again. Now NetMerge disconnects the Windows VPN first, and the engine waits until that address is free before it starts its adapter. A VPN left connected by a NetMerge that closed unexpectedly is disconnected before merging starts.
- **Windows VPN (test): measured.** The Windows VPN path tops out far below NetMerge's own adapter:
  - **GitHub's Windows machine:** 26 Mbps whether 1 or 4 downloads run, against 275 Mbps (1 download) and 1,378 Mbps (4 downloads) directly.
  - **A real PC with 113 Mbps across two lines:** 37–52 Mbps.

  Neither a larger packet size (Windows sets the VPN to 1400 anyway), a larger receive buffer, nor the platform's packet queues changed it. This is a limit of Windows' VPN plug-in system. A new automatic test on Windows measures it on every change to this path.
- The helper can be told to catch only some address ranges (used by that test), and then always includes NetMerge's own 198.18.0.0/16.

## 3.23.4

- **Windows VPN (test): the helper reads NetMerge's settings.** The helper started at last (3.23.3), but it rejected the settings NetMerge sent, because they were in the web-safe Base64 kind and .NET only reads the standard kind. NetMerge now sends standard Base64.
- **Tested on a real Windows machine on every change.** A new GitHub job on Windows 2022 installs the freshly built helper the way NetMerge does, connects the "NetMerge" Windows VPN, and checks that the plug-in reaches NetMerge's port with the right token. The first run passed: helper installed, VPN connected with its own "NetMerge" adapter at 198.18.0.1, the plug-in said hello, and it disconnected cleanly.

## 3.23.3

- **Windows VPN (test): the helper's link is opened with PowerShell.** On a real PC, the task from 3.23.2 ran, but Explorer did not treat the helper's link as a link and opened a "This PC" window instead, so the helper still never started. The task now opens the link with PowerShell's Start-Process, which handles it the way the Run box does.

## 3.23.2

- **Windows VPN (test): the helper now really starts.** NetMerge runs as administrator, and Windows does not start Store-style apps for an administrator program, not even through Explorer. On a real PC the helper installed fine but never received NetMerge's request, so the VPN was never created. NetMerge now opens the helper's link through a one-off scheduled task that runs as the signed-in user without administrator rights (like typing it into Run), and removes the task right after.

## 3.23.1

- **Windows VPN (test) no longer stops merging from starting.** The engine's private port for the helper was picked at random, and on some PCs it fell inside a range Windows keeps for itself (Hyper-V, WSL and Docker reserve such ranges). The engine then could not start ("access forbidden"). NetMerge now checks the port each time before the engine starts. If the port can't be used, NetMerge takes one that Windows hands out (Windows never hands out a reserved one) and passes the new port to the helper.

## 3.23.0

- **Test: catch traffic through Windows' own VPN.** Protection › Routing exceptions has a new choice, "How NetMerge catches traffic". "Windows VPN (test)" uses Windows' built-in VPN feature instead of NetMerge's own Wintun adapter. That is the way a Microsoft Store edition would have to work, since the Store does not allow Wintun. Merging, rules, failover and everything else stay the same; only the way packets reach the engine changes.
  - The first time, NetMerge downloads a small helper app ("NetMerge Windows VPN (test)", built from `winvpn/` and published on a `winvpn-test` pre-release, both removed in 3.23.6), trusts its test certificate on this PC, and installs it. The helper connects a Windows VPN called "NetMerge" and passes every packet to the engine over 127.0.0.1. Only the helper holding this PC's secret token is listened to.
  - Switching back to "NetMerge's own adapter" disconnects the VPN. Quitting NetMerge disconnects it too.
  - This is a test. If merging stops working with it, switch back. If NetMerge ever closes unexpectedly while the test is on, disconnect "NetMerge" in Windows Settings › Network & internet › VPN (NetMerge also does this itself the next time it starts).

## 3.22.11

- **The same-provider warning can no longer be hidden.** NetMerge did detect two lines with the same public address, but the Overview headline shows one message only. A line that is not plugged in (for example an old phone-tethering adapter that is still in the list) took that place, so the warning was never seen. Now:
  - The headline puts the problems that matter most first: a line without internet, then the same provider, then used-up allowance, then a line that is not connected. Any other problems are named underneath ("Also: …").
  - Each card of those lines carries a "Same provider as …" tag.
  - Activity (and the log) records when lines start, and stop, sharing one public address.

## 3.22.10

The same kind of failover as 3.22.9 gave the VPN, everywhere a line is pinned:

- **Apps set to "Only <line>" no longer fail when that line goes down.** While the line has no internet (or is out of allowance), the app uses the merge; once the line works again, its new connections go back to it. What the app had open on the dead line is closed so it reconnects straight away. Before, the app stayed on the dead line until it was unplugged.
- **A line that joins another network starts fresh.** When a connection moves to another router or Wi-Fi network without being unplugged, what was open on it was made through the old network and would hang until it timed out (minutes, for a VPN or a call). NetMerge now closes those connections, and the apps reopen them through the new network at once.
- **An adapter that is unplugged and plugged in again gets a fresh socket.** Windows gives it a new interface number, and the engine kept sending UDP from the socket made for the old one, which failed every time. After three failed sends the engine now closes that socket, and the next packet opens a new one.

## 3.22.9

- **A VPN moves off a line that stops working.** With "Line used by your VPN" set to Wi-Fi, a VPN stayed on Wi-Fi after the Wi-Fi lost its internet: the VPN rule pointed at the chosen line even when it was down, and a VPN that keeps retrying over the same UDP address never went quiet long enough to be routed again. Three changes:
  - The VPN uses the chosen line only while it works. Otherwise it uses the first wired line that works, else any line that works. Once the chosen line is back, new VPN connections use it again; a VPN already connected elsewhere is left alone.
  - When a line stops working or is unplugged, NetMerge updates the engine at once and closes what is still open on that line. Apps (a VPN that is "connecting", a call) open again on a line that works.
  - The engine forgets a UDP flow after three sends fail on its line, so retries are routed again.
- **A line that goes down is noticed sooner.** After one failed check, NetMerge checks that line again after 2 seconds (with a shorter wait) instead of after 10, so a line without internet is left out within about 10–30 seconds instead of about a minute.

## 3.22.8

- **The window stays smooth with the debug log on.** With "debug log" switched on, NetMerge wrote a line to its speed log every second while it held the window's numbers, so on a slow disk the speeds and graphs could freeze for about 3 seconds at a time. The speed log is now written in the background, and if the disk falls far behind a few lines are skipped (and the log says how many) instead of holding everything up.

## 3.22.7

- **Diagnostics reports go out every 6 hours as intended.** On at least one PC, NetMerge sent its diagnostics report every hour instead. Each report now records why it was sent, and NetMerge notes in its log if it cannot keep track of when it last sent one, so the cause can be found. An empty leftover crash file, which could also cause hourly reports, is now cleared. Nothing changes in what a report contains.

## 3.22.6

- **No more needless reconnects when the PC is busy.** If NetMerge was held up for 20 seconds or more (for example while the PC was very busy), it thought the PC had just woken from sleep and restarted its network engine, which briefly cut every download and call. This could happen several times in a few minutes. Now NetMerge only does this when Windows says the PC actually slept, or after a pause of several minutes. Waking from real sleep works as before.

## 3.22.5

- **No false crash report when Windows shuts down.** When you shut down or restart Windows, Windows can close NetMerge's network engine a moment before it tells NetMerge it is shutting down. NetMerge took that as a crash: it showed "The network engine stopped unexpectedly", sent a crash report and tried to restart the engine. Now it waits a few seconds for Windows to confirm the shutdown and writes a plain note to the log instead. A real crash is still reported.

## 3.22.4

- **Pressing "Update now" twice no longer shows an error.** A second press while the update was still downloading used to say "there is no update to install". The button now turns grey as soon as you press it, and a second press is simply ignored while the update is under way.
- The update log no longer says NetMerge "did not close" when it had in fact already closed.

## 3.22.3

- **Removed "Correct a wrong number" from Usage.** It was added so people could repair days that an old counting bug (3.11.17 and earlier) had inflated by about 4 GB. That bug is fixed and guarded: impossible counter jumps are thrown away, counters read across sleep are not trusted, and 64-bit counters are used. Each guard has its own test. The page no longer has a form for typing figures in, and the usage API is now read-only. The usage already recorded is not changed.

## 3.22.2

- **The same-provider warning follows a network change within seconds.** Before, a line's public address was only looked up again every 5 minutes, so after moving a line to another provider the warning stayed. Now NetMerge notices a connection that joins another network (other router, other address or other Wi-Fi network) within about 3 seconds, forgets its old public address, and looks it up again at once. The warning goes as soon as the old address is forgotten, and comes back only if the new reading matches again. Lines are now looked up at the same time instead of one after another.
- **Wi-Fi network name on Overview.** A Wi-Fi card shows the network it is on ("Home · Intel Wi-Fi 6 · 866 Mbps"). Windows 11 24H2 and later only share the name with apps allowed to use location; without that, the name is left out and the log says why once.
- New connections are found every few seconds instead of every 10.

## 3.22.1

- **Switching an app's line is quicker.** Choosing a rule in Apps, or switching a line off, is now saved immediately instead of after a short pause. Applying it no longer reads the block lists again: a list that has not changed is reused, so a change takes milliseconds even with ad blocking on. The app's open connections are closed right after, so it reconnects on the new line straight away. The log records how long each move took.
- **Apps show their real names.** Apps now shows the name a program gives itself, the same one Task Manager shows ("Microsoft Teams", "Google Chrome"), with the process name (ms-teams.exe) in small text underneath. The list is sorted by these names, and the search box finds an app by either.
- **README:** a new section, "Changing an app's line", explains what moves at once and what keeps its line.

## 3.22.0

- **Changing an app's line takes effect at once.** Before, a new app rule (or a line switched off) applied only to connections the app opened afterwards: an app that keeps one long connection, such as a Teams or Zoom call, a game or a VPN, stayed on the old line until it closed that connection by itself, sometimes for hours. Now NetMerge closes that app's open connections right after you change its rule, and the app opens them again over the new line. For a call this shows as a short "reconnecting". The same happens to everything on a line you switch off. Changing the traffic mode still leaves open connections alone, because that would interrupt every download and call on the PC.
- **The apps list stays still.** "Using the internet now" is sorted A–Z by default, so rows no longer jump around as speeds change. Choose "Most download" for the busiest first; the choice is remembered. An app whose connections all closed stays in the list for two minutes, marked quiet, with its rule menu still there, instead of disappearing under your mouse.
- **Search apps.** A search box above the list finds an app by name as you type. Esc clears it.

## 3.21.7

A cleaner problem report. Nothing in the window changes.

- **No more false IPv6 warning when merging starts.** Each time merging started, the log warned that IPv6 could not be captured, even though NetMerge leaves IPv6 alone unless you turn it on. That warning no longer appears, so real problems stand out in the log.

## 3.21.6

Better problem reports. Nothing in the window changes.

- **A pause in the live speeds says what caused it.** When NetMerge's once-a-second speed reading is held up for a few seconds, the log now names the step that took the time (reading the network adapters, waiting for the engine, or Windows not running NetMerge for a moment), so the cause can be found and fixed.

## 3.21.5

Better problem reports. Nothing in the window changes.

- **Shutting down is no longer reported as a crash.** When Windows shuts down, restarts or signs you out, NetMerge now saves its data, stops merging (which puts your normal network settings back) and notes why it closed. With Fast Startup, a normal shutdown used to look like a crash.
- **Sleep and wake are noted.** If the PC never wakes up (for example, the battery runs out while it sleeps), the next start says so instead of calling it a crash.
- **A slow start-up says where it is stuck.** If merging takes more than a few seconds to start, the log now shows which step it is on, so a start that fails with "The engine did not respond" can be explained and fixed.

## 3.21.4

Tidier problem reports. Nothing in the window changes.

- **Old messages are no longer sent again and again.** When a message in NetMerge's log ran over several lines, the extra lines were included in every diagnostics report afterwards. Each report now holds only what is new.
- **Reports name the engine version** instead of leaving it blank.
- **Quitting no longer logs a false problem** about the window closing.

## 3.21.3

Clearer words throughout the window, after a read-through of every page. Nothing works differently.

- **Examples use reserved addresses.** Every example address is now from the ranges set aside for documentation (`203.0.113.5`, `198.51.100.x`), never a real one.
- **No more "connections" meaning two things.** "Connection" now means one of your lines (Ethernet, Wi-Fi, phone). The websites and downloads NetMerge shares out are called that:
  - On the Overview: "Each newly opened website or download goes to the line with the most spare speed".
  - On each card, "Share of the work" is now **Share of new connections**. Its tooltip says how it differs from Share of traffic.
  - In Apps, "8 conn" is now **8 open**.
  - In Advanced, the balancing text uses the same words.
- **Times and dates read naturally.** "132h ago" is now **5 days ago**, and "Checked 109 h ago" is now **Checked 5 days ago**. Usage shows **Nov 1 to Dec 1** and **busiest Nov 9** instead of 2026-11-01 style dates, and so do the daily chart, the table and the correction list.
- **Plainer speed test.**
  - "Throughput" is now **Live speed**.
  - "Parallel streams" is now **several downloads at once**.
  - The graph caption says what a gap means.
- **Plainer explanations elsewhere.**
  - Routing exceptions: banks can log you out "if your internet address changes while you are signed in".
  - The default preset is "your own settings, as they were before you used a preset".
  - The usage correction points to Windows' own data usage page.
  - When the window loses contact with NetMerge it says **Lost contact with NetMerge**.
- **Less filler.** The page subtitles say what each page is for. The "WORKSPACE" label above every page title and the "Local control center" footer are gone. The menu is headed "Menu", and the footer says "Runs on this PC".
- The tour video, the preview and the screenshots show these words.

## 3.21.2

- **Ranges written with x.** In Protection → Routing exceptions, "Skip NetMerge for these addresses" now accepts a range the way people write it: `198.51.100.x` (or `198.51.100.*`) means every address from 198.51.100.0 to 198.51.100.255, and `198.51.x.x` the whole 198.51 block. It is saved as the network range Windows uses (`198.51.100.0/24`) and shown back as you wrote it. The old form with `/` still works. Before, `198.51.100.x` was refused with only "That does not look right", while the help text itself wrote 192.168.x.x.
- **Clearer messages.** A wildcard in the middle (`198.x.100.5`) is refused with the reason: it is not one range of addresses. A number above 255 is refused with the rule. The same range added twice in two different ways is noticed.
- **Clearer help text.** It explains single addresses, ranges with x, and that your local network already skips NetMerge.

## 3.21.1

- **A rounder speedometer scale.** The dial now picks a top speed that divides into clean quarters (for example 0–160 Mbps, with marks at 40, 80 and 120), so it never shows numbers like 37.5 or 112.
- **The README shows NetMerge working:** a short animated preview of the Overview, and a 78-second tour video recorded from the real window, plus fresh screenshots.

## 3.21.0

Refinements to the 3.20 look. Only the window changed; merging, the engine, routing, DNS, sharing, settings and updates work exactly as before.

- **A larger, clearer merge picture.** The picture takes more of the width. The streams now curve in and meet the hub side by side, each with a soft lit underlay, and are shaded from the connection's colour into the hub's.
- **Uploads you can see.** Downloads flow from each connection into the hub as before. Uploads now travel the other way, as smaller pale sparks, so the two directions can be told apart. Both follow each line's measured speed.
- **Every connection keeps its place.** A line that is unplugged, switched off, without internet, standing by or still being checked stays in the picture and shows that state. Each source has a status light: green working, blue idle, amber held back or checking, red no internet. Before, an unplugged line disappeared and the picture was rebuilt.
- **Failure and recovery are clearer.** When a line loses internet, what was on its way fades out in red, and the stream and card turn red. When it comes back, one bright pulse runs along its stream and its card glows green twice.
- **A cleaner speedometer.** The number is larger and glides to each new reading in half a second; a change such as merging off still shows at once. There are fewer marks, and a calmer glow that no longer softens the text.
- **Connection cards.** The live graph is a smooth curve with a glowing dot on the newest reading. The speeds, upload and response time are easier to read. The share bar is clearer. The status chips are outlined, and blink for "checking" and "no internet". A card is tinted red when its line has no internet.
- **Small things.** Usage bars light up when pointed at and the others dim. Secondary text is slightly larger.
- **Still light.** The picture draws at most 30 frames a second with a lower particle limit than 3.20. If a frame takes too long on a slow PC, it lowers its detail by itself. The animation setting (Normal / Reduced / Off) and the pause while hidden work as before.

## 3.20.0

A new look: **Quantum Flow, Mission Control and Aurora Glass.** Only the window changed; merging, the engine, routing, DNS, sharing, settings and updates work exactly as before, and your settings carry over.

- **Quantum Flow on the Overview.** Each connection is a glowing source. Light flows from it into the NetMerge hub and on towards the totals. How much light flows follows that connection's measured download speed. A line that is off, has no internet or carries nothing sends no light, and a line with no internet is drawn broken in red. With merging off, nothing moves. Every particle keeps its connection's colour all the way: each download still runs over one connection, and NetMerge chooses which one. Point at a connection to see its readings.
- **Mission Control.** The combined-speed gauge now has the NetMerge mark in its hub and a soft halo, and the hub brightens a little as traffic arrives. The live traffic chart draws smooth glowing curves.
- **Aurora Glass everywhere.** Slow cyan, teal and violet light behind every page, translucent panels with a fine lit edge, gradient buttons and switches, glowing navigation, softer dialogs and toasts, and gentle page transitions. Dark and light are both redesigned, including the pictures in Settings → Appearance.
- **New setting: Settings → Appearance → Animations** (Normal, Reduced or Off). Normal follows Windows: with Windows' animation effects off, it becomes Reduced by itself. Off keeps everything still. The moving picture draws only while the Overview is visible and stops when the window is hidden or minimized.
- **Light on your PC.** The animation draws at most 30 frames a second, has a fixed limit of particles, and never measures the page while it draws. Measured in a browser without a graphics chip, against 3.19.0: the window keeps 60 frames a second and about the same work and memory. Frosted blur is kept only on dialogs and toasts, where it shows; on the big panels it cost half the frame rate and changed nothing visible. With Windows' "Transparency effects" off, the panels are solid.

## 3.19.0

- **Problems are found without asking you for logs.** NetMerge can now send a short diagnostics report every 6 hours, and soon after a crash. The first-run screen has a "Send diagnostics" checkbox (ticked by default), and **Settings → Maintenance → Send diagnostics** turns it off at any time. A report holds a random installation number, the version, Windows and the PC model, your settings as on/off values and counts, a summary of your connections, and NetMerge's own log with addresses, hardware addresses, device names and your Windows user name taken out. It never holds the websites you visit, the apps you use or your files. If you used NetMerge before, the Activity list tells you once that this is on. Details are in the README, section Diagnostics.
- **Much more in the log.** Why the last run ended (Windows shut down, or NetMerge ended unexpectedly), Windows version and PC model at start, every start and stop of merging and what asked for it, connections appearing, going away or moving to another network, which settings changed, sign-in pages on hotel or café Wi-Fi, errors the window met, and what the updater did. Failures that used to be dropped silently (saving settings, usage, history; reloading the engine; stopping a conflicting service) are now written with the place in the code. Failed connections and failed health checks are counted per line and cause and written once a minute, without website names.
- **A crash no longer stops part of NetMerge for good.** If the statistics, health checks, balancing or another background task crashed, it stayed stopped until NetMerge was restarted. It now starts again by itself, and the crash is kept for the next report. When the network engine stops unexpectedly, its last output is kept too.

## 3.18.1

- **Click a picture to choose the look.** In Settings → Appearance the Light and Dark pictures did nothing when clicked; only the buttons below them changed the theme. Now each picture is a button too, the chosen one is outlined and marked, and there is a third picture for System (follows Windows). The buttons below still work and stay in step with the pictures.

## 3.18.0

- **One engine, built in.** NetMerge's own network engine is now the only one. The separate engine that NetMerge used to download (about 60 MB, in the `core` folder) is gone: nothing is downloaded on first start, and an old `core` folder is removed the first time 3.18.0 starts. Before this change the two engines were compared once more side by side on GitHub's machines, with the same settings:

  | | Windows PC (real internet) | Test network (Linux) |
  |---|---|---|
  | Start | 73% faster | 48% faster |
  | Connection / response time | 5 to 8% faster | 83% faster (TLS 72%, UDP 92%) |
  | Downloads | Cloudflare 15% faster; Google about the same (8 parallel: 4% slower, within the noise) | 4 to 25% faster |
  | Memory (peak) | 60% less | 59% less |
  | CPU | 67% less | 23% less |
  | Blocked sites refused correctly | | 40 of 40 (previous: 30) |

  Every setting NetMerge writes is understood by the engine; a new test checks this for 13 combinations of settings.
- **Removed: Settings → Advanced → Network engine and Network engine mode.** There is nothing to choose any more; those modes only applied to the previous engine. Settings → About shows the engine's version.
- **Settings → About.** Who made NetMerge, with links to nisarworks.com and to the source code.

## 3.17.5

- **Diagnostics now show what each line carried.** The diagnostics zip includes the last minutes of per-line speeds, connections and slots (kept even when the debug log is off) and the list of open connections with the line each one uses. A friend's zip about an unused hotspot could not show this before: the per-second record was only written with the debug log on.

## 3.17.4

- **A struggling line no longer draws new connections.** In a speed test on the real PC the cable suddenly carried only 7 of its usual 64 Mbit/s while its response time rose from 90 ms to 430 ms; because NetMerge remembered how fast it can be, it kept giving it 4 to 6 of every 8 new connections. Now a line that carries far less than its usual speed while its response time has risen to several times its usual one counts as full: new connections go to the other lines until it recovers (shown as "congested" in the diagnostics). A line at full speed, a line with room to spare and a line that is merely a little slower are not affected (checked against the readings from the PC's log). This is decided by NetMerge itself, so it works the same with either engine. Connections that are already open stay where they are; a connection cannot move to another line.

## 3.17.3

- **Wi-Fi took no part in a speed test (NetMerge engine).** Found in the PC's logs: 11 seconds before the test, nvidia's update server did not answer on Wi-Fi (it does not answer on either line, every hour). The engine then passed Wi-Fi over for 15 seconds, so all 8 of the speed test's connections went to the cable and Wi-Fi carried nothing. A line is now passed over only when another line made the same connection while it failed or hung, and then for 10 seconds; when every line fails the same connection (a server that is down), no line is blamed.

## 3.17.2

Fixes from five hours of the NetMerge engine on the real PC (3.17.1, both lines, 2,650 connections, 289 blocks counted):

- **No IPv6 through the NetMerge engine when IPv6 is off** (NetMerge's setting, as with the standard engine). The virtual adapter offered an IPv6 path, so Windows tried IPv6 first (Teams did) through lines that have none, and those attempts waited until they failed.
- **Merging shows as on only once traffic really flows through the NetMerge engine.** Its first start on the PC took 3 seconds to get capture ready (the firewall permission is added once; later starts skip it), while NetMerge already said it had started.
- **Adapters are listed with Windows' own function instead of PowerShell**: about a millisecond instead of seconds, and no more "adapter scan failed" (seen 7 times in the PC's log). Checked against PowerShell's list on a Windows machine in CI.

What the PC's log showed about the NetMerge engine itself: every connection was named with its program, websites with their names; connections that failed: 7 in 5 hours (the standard engine, the 1.5 hours before on the same PC: 25), of which 5 were nvidia's server not answering on either engine; 7 connections were rescued by moving to the other line within about a second.

## 3.17.1

- **The NetMerge engine now really starts.** In 3.17.0 it refused NetMerge's own settings file (the file starts with a comment line, which the standard engine accepted and the new engine did not), so NetMerge went back to the standard engine after a few seconds. Found in the logs of the first test on a real PC; the engine test now writes the settings file exactly as NetMerge does.
- **Compared with the standard engine, side by side, every time the engine changes.** A new check runs both engines in turns with the same settings, on a Windows machine (internet) and on a private test network (no internet noise, a 350,000-name block list like the real one). In the latest runs the NetMerge engine was ahead of the standard engine or level with it on every measurement (on the internet, HTTPS, UDP and the Cloudflare download came out level, within the variation between runs); the latest results:

  | | Standard engine | NetMerge engine |
  |---|---|---|
  | Start until traffic flows through it (Windows, with block lists) | 1.2 s | 0.39 s |
  | New connection, small page (Windows) | 55.2 ms | 53.3 ms |
  | One download (Windows, Google) | 445 Mbit/s | 741 Mbit/s |
  | 8 downloads at once (Windows, Google) | 1,229 Mbit/s | 1,696 Mbit/s |
  | Engine memory, peak (Windows) | 150 MB | 59 MB |
  | Engine CPU time for the same work (Windows) | 5.0 s | 0.7 s |
  | New connection (test network) | 5.8 ms | 0.7 ms |
  | 64 downloads at once (test network) | 3.9 Gbit/s | 5.2 Gbit/s |
  | Blocked websites refused correctly, of 40 (test network) | 30 | 40 |

  The standard engine let plain-web ads on port 8080 through; the NetMerge engine refuses them by name, and writes the website's name (not its address) in the log, so "Blocked today" shows names. Internet results vary from run to run; the full tables are in the "Engine comparison" checks on GitHub.
- **What was changed to get there:** the adapter is set up with Windows' own network functions instead of a netsh program per setting (capture ready in a fraction of a second); the adapter is created while the block lists load; block lists load twice as fast and take 8 MB instead of tens of MB; checksums are updated only for the changed parts of each packet; the program of a connection is looked up while the connection's first bytes are awaited, from the matching table only; adapters are found by name directly (2 ms less per new connection on Windows); lost DNS answers are asked again.
- **Switching engines while NetMerge is closed** now starts the chosen engine instead of keeping the other one running.
- Error messages about a failed engine start show only that engine's own lines.

Still not tested on your PC: please switch to the NetMerge engine in Settings → Advanced and use it as usual.

## 3.17.0

- **NetMerge's own network engine, to try.** Settings → Advanced → Network engine now offers "NetMerge engine (testing)" next to the standard engine. It is written for NetMerge only, is part of NetMerge.exe (nothing extra to download) and does what NetMerge uses: merging over your lines, app and website rules, blocking, call protection, sharing with phones (proxy and Shadowsocks), and capturing the PC's traffic. New connections that would wait on a line that does not answer are moved to another line within about a second. If it cannot start, NetMerge uses the standard engine by itself and says so; Settings → Advanced → Engine shows which one runs. The standard engine stays the default.
  - Tested: every check NetMerge has for an engine passes in CI with the new engine, the capture test runs on Linux and on a Windows machine (Wintun) in CI. **Not yet tested on a real PC with several lines**: please try it there and switch back if anything misbehaves.
- **The window no longer freezes while merging starts.** Starting the engine used to hold the window for up to 15 seconds.
- **NetMerge only closes its own engine.** It used to close every program of the standard engine's name on the PC, including other programs' copies.
- **Speeds keep updating while the engine is checked.** The engine check every 5 seconds could hold up the speed reading for several seconds (seen 40 times in a real log as "sampler was held up").
- **Line choices are set again right after settings change.** Saving a setting reloads the engine, which forgot which line each slot used until the next check ("slot check" lines in the log).
- **Data used while NetMerge is closed is counted.** On the next start NetMerge adds what each adapter carried in between (to that day), unless Windows restarted meanwhile. Adapters' 64-bit counters are used for this, so more than 4 GB is counted right.
- **Update check works when GitHub's API refuses** (it allows 60 checks an hour per internet address, which mobile networks share): NetMerge then reads the release page instead.

## 3.16.3

- **Blocked ads from shared phones are now counted.** Ads were already blocked for a phone using Sharing, but "blocked today", the total and the "Blocked today" list missed them: NetMerge looked for a program name in the engine's log line, and a phone's line has none. On a real PC's log the old count caught 97 of 3,183 blocked connections (the other 3,086 came from a phone); now all are counted. A phone's entries show as "Shared device (its address)". Its websites may appear as an address instead of a name, because that is what the engine reports for them.

## 3.16.2

- **Allowed websites now follow your rules.** With blocking on, a website on an allow list used to skip every rule after it: an app sent to one line (or to skip NetMerge) was merged anyway for that site, a bank or login site you allowed could be spread over several lines, and an allowed call address left the steady call line. Now an allowed website is simply not blocked, and goes on to your app rules, call protection, "keep on one line" list and the built-in bank rule like any other site. This also covers the sites NetMerge always allows (GitHub, jsdelivr, gstatic and Microsoft's connection check). Checked with the standard engine version NetMerge used then: it accepts the new rule, refuses blocked sites and lets allowed ones continue; the "blocked today" counts read the engine's new log line.
- **One list of blocked websites.** "Most blocked today" and "Blocked today" showed the same websites. They are now one list, most blocked first, with a bar next to each count and the Allow button.

## 3.16.1

Every text in the window was checked against what NetMerge really does, and corrected where it did not match. Nothing else changed.

- **Overview:** "Peak speed" and "Downloaded" now say they count since NetMerge opened (they did not reset when merging started). The status line describes the mode you use: spare speed (Smart), turns by your shares (Classic), or one line per website (steady sites).
- **Traffic mode:** "steady sites" says it uses the shares you set; one-line mode says the other connections (all of them) wait as backup; Classic balancing is described as taking turns by your shares.
- **Roles and calls:** "Only when the others are busy" and the call protection that keeps downloads off the call's line work only with Smart balancing in "fastest" mode; the texts now say so. A connection that is not plugged in no longer says "or no internet".
- **Settings:** Connection balancing points to the shares on each connection card (they moved to Overview); Compatibility engine mode warns that it is much slower; NetMerge checks for new connections about every 10 seconds and for updates every 6 hours; detailed logging and backup (no passwords, no phone names) are described as they work.
- **Protection:** local network addresses and websites with "bank" in their name already have built-in rules; the VPN list names more clients and says Automatic picks the first wired line; blocking also covers phones you share with. The stronger block list now points to the "Blocked today" list by its real name.
- **Also:** the speed test takes about two minutes; suggested shares say when they are used; encrypted DNS falls back within a few minutes; app rules point to the traffic mode, not "the Overview setting".

## 3.16.0

- **A real speedometer on Overview.** The combined speed is now a gauge with a needle, tick marks and a scale. The arc fills and the needle moves with the real download speed, and the colour changes with it: grey when idle, amber for light use, yellow when busy, green near top speed. The scale follows this session's top speed, so it fits your connections. The thin inner ring still shows each line's share.
- **A small gauge on every connection card**, coloured the same way, next to that line's speed.
- Only the window changed: merging and everything else work exactly as before.

## 3.15.0

The whole window now has the look of the new Overview. Only the window changed: merging, usage counting, settings and everything else work exactly as before.

- **Each connection in one place.** Your connections now have one card each, on Overview: live speed, a 90-second graph, share of traffic and response time on top, the on/off switch in the corner, and its name, addresses, share of the work and "when to use" under **Settings** on the card. The Connections page no longer repeats them.
- **Connections → Traffic mode.** Choose how your lines work together with three pictures (fastest, steady sites, one line only) instead of a drop-down list, with a count of connections found, in the merge, waiting and unplugged.
- **Usage.** A ring for each connection (its share of the data, or of its allowance), a period total with a colour split, the last 7 days as small bars, and a 31-day bar chart above the daily table.
- **Apps.** A summary of apps online, download speed and rules; each app has a coloured initial and a speed bar.
- **Protection.** Blocking opens with a shield and the day's count; the most blocked websites are shown as bars. Routing exceptions and DNS have the same clear header.
- **Activity.** Events are a timeline with counts for today, problems and in total; logs read like a terminal.
- **Presets and Settings.** Each preset has its own icon; Settings sections have clearer headings.

## 3.14.0

A redesigned Overview. Only the window changed: merging, usage counting, settings and everything else work exactly as before.

- **One picture of the merge.** Each working connection flows into one ring that shows the combined speed. Each line's slice of the ring and the thickness of its ribbon show its share of the traffic right now, and the ribbons move while data flows. Upload, peak speed, data downloaded and running time sit next to it.
- **Live speed by connection, on Overview.** Every connection has its own card with its current download and upload speed, a 90-second graph, its share of the traffic and its response time. A line that is unplugged, off or standing by is shown dimmed with its status.
- **Each figure in one place.** Live figures (speed, graph, response time, share of traffic) are now only on Overview, data used today is on Usage, and the Connections page keeps what you set there: on/off, name, addresses, share of the work and preferences. The short connection list and the numbers in the chart legend, which repeated the same speeds, are gone.
- **Clearer last 24 hours.** The graph has a speed scale, grid lines, shaded areas and each connection's peak and average. Recent activity is now a short timeline next to it.

## 3.13.1

- After an update the window now refreshes by itself. Before, it showed "NetMerge was updated. Reload when you are ready" and kept running the old version until you clicked Reload. If you are in the middle of something (a setting being saved, an open dialog, typing in a field, or unsaved text on another page), it waits and refreshes once you are done.

## 3.13.0

- The download manager is no longer part of NetMerge. It is now a program of its own, **Pullwell** (https://github.com/nisar87/pullwell). Like any download manager it opens many connections, and while NetMerge is on those connections are spread over all your lines.
- Nothing is deleted: files you downloaded, the old list and its settings stay where they are. If you used the old download manager, **Settings → Download manager → Save old list** saves the list in the format Pullwell imports.
- The Downloads page, its settings and the browser extension are gone. Uninstall the NetMerge extension from your browser and use Pullwell's own. Old links to the Downloads page open Settings.
- Presets no longer pause or slow downloads. Merging, usage counting and all other features are unchanged.

## 3.12.0

- A redesigned desktop control center with light, dark and system themes, clearer connection status, responsive navigation, local icons, accessible dialogs and restrained motion. Connection, download, app, usage, protection, sharing, activity and settings controls have dedicated pages, with advanced options still available.
- Speed tests now have one large live speed meter, a throughput graph and expandable details for individual connections, parallel streams and recommendations. The mobile-data warning remains visible.
- Downloads have compact, clearly labelled action icons, bulk controls and paged transfer lists. New transfers appear in the selected sort order, explicit queue moves update the displayed order, and a failed first refresh can be retried immediately.
- Download and browser preferences keep the final choice when settings are changed quickly while a save is pending. App-routing edits stay attached to the correct process when the rule list changes in another window.
- Re-adding a stopped download preserves the existing copy and accurately reports its restart. Usage corrections retain edits during refreshes, and missing usage readings are handled without a page error.
- The browser extension popup matches the new interface while preserving pairing, capture settings and interception behavior.
- Windows executables now include the NetMerge icon at eight sizes, alongside release product and version details. The window title remains compatible with the existing tray controls.
- The stable 3.11.25 merging engine, download backend, update behavior and saved settings formats are unchanged; this release brings the redesigned frontend and desktop branding to the stable app.

## 3.11.25

- No changes to the program: this release checks on a real PC that the new update step of 3.11.24 installs a newer version correctly.

## 3.11.24

Found in a full review of NetMerge:

- Security: any website open in a browser could make NetMerge act through a plain link or image pointing at 127.0.0.1:9196: turn merging off, quit NetMerge, start a speed test (using mobile data), change the line shares or block settings. Everything that changes something now accepts only the page's own request (POST with NetMerge's header), which other websites cannot send.
- Usage: a byte counter read across a long gap (the PC waking from sleep) is no longer counted. A USB adapter's counter often restarts during sleep, and over hours such a restart could pass as believable traffic and add up to about 4 GB of false usage.
- The network engine's download is now checked against a fingerprint fixed inside NetMerge, not only against the one listed next to the file.
- Updating: if keeping a copy of the running version failed, the update could put back an older version instead. The new version is now put in place with a few retries, and the previous one is restored only if the program file is missing.
- The desktop shortcut was not created when the folder name contains an apostrophe (C:\Users\O'Brien).
- A second launch could hang if another program held NetMerge's port without answering.
- The speed test page now says that it uses real data on every connection (about 100-300 MB on a mobile line).
- The crash log is started afresh once it passes 1 MB.

## 3.11.23

- A line that was just plugged back in (a USB phone, a Wi-Fi stick) could show "Too slow to help: standing by" for a few seconds. The label was shown whenever a line had no share of the connections, and a returning line has none until the next split is settled. It now appears only when NetMerge has really judged the line far slower than the best one.

## 3.11.22

- Downloads: a name you type in the add window is now kept. Before, the server's name always replaced it (found on a real PC). Names suggested by the browser still give way to the server's, as before.

## 3.11.21

- Downloads, the end of a file: when every piece was handed out, a connection that finished early could only race a piece already running on another line, so the last pieces crawled along on single slow connections (seen on a real PC: the last 4 MB of a 148 MB file took 3 seconds while the Wi-Fi's slow connections held them). Now an idle connection takes the second half of the biggest piece still running, again and again, until the halves get small. Interrupted downloads still resume where they stopped.
- Downloads: fixed a data race found by the race detector: the download list could read a download's size and pieces while that download was still starting up.
- Downloads: pasting a link again whose download failed or was paused now restarts that download, instead of quietly doing nothing. The add window says so ("already in your list but stopped"). "Add, start later" still leaves it alone.

## 3.11.20

- Downloads: some servers refuse a download unless the request names the page it came from (a `Referer`), which browsers always send. Seen with Cloudflare's speed-test link, which failed with "the website refused the download" although it works in a browser. When a server refuses the first request and no referer was given, NetMerge now asks once more with the site's own address as the referer (IDM does the same). A referer passed by the browser extension is kept unchanged.

## 3.11.19

- A connection is now called "too slow to help: standing by" only when it is under a tenth of the best connection in both directions. Before, download and upload were added together, so a phone that downloads well but had never been seen uploading could flip between normal and "too slow" with no connections (seen on a real PC: 18 Mbps down, 0.6 up, next to a wired line of 93 down and 99 up).

## 3.11.18

- Usage: the same counter restart that confused the line speeds (3.11.17) also added about 4.3 GB to that day's usage in each direction, which could wrongly use up a monthly allowance. New on the Usage page: "Correct a wrong number" (choose the connection and the day, type the real figure). The rejection of impossible counter readings now has its own test using the exact numbers seen on a real PC.

## 3.11.17

- Fixed a merge problem that appeared after a connection was unplugged and plugged in again (a USB phone, a Wi-Fi stick): when the adapter's byte counter restarted, NetMerge read it as billions of bytes in one second, learned that as the line's speed and saved it. Every other line then looked "too slow to help: standing by" and all connections went to the phone, even after restarting. Impossible counter readings are now thrown away (for speed and for usage), no line can be remembered as faster than its adapter can carry, and the saved speed memory is reset (it is relearned within seconds).

## 3.11.16

- "Show in folder": the Explorer window was not being found because its title can carry " - File Explorer" after the folder name. It is now matched correctly, and the log lists the Explorer windows it saw when it cannot find one.

## 3.11.15

- "Show in folder" again: on a real PC the folder still opened behind NetMerge. The window is now also lifted to the top of the stack and the system is asked to switch to it, and the log records whether the Explorer window was found.

## 3.11.14

- "Show in folder": the first fix was not enough, because Windows does not let a background program take the focus. NetMerge now joins the input of the window that has the focus for a moment, so the folder comes to the front.

## 3.11.13

- Downloads: "Show in folder" now brings the Explorer window to the front. Before, the window opened behind the NetMerge window and only the taskbar button flashed.

## 3.11.12

- "Start with Windows" can no longer be switched on from a copy of NetMerge that was started with its own data folder (`-root`, used for tests and development). The start-up task is one per computer, and such a copy would have replaced the real installation's task with one that starts the wrong folder.
- Overview: the "Only one connection is active" message was shown twice (a banner and the status line). Only the status line is left.

## 3.11.11

- NetMerge.exe now carries Windows file details (product name, version, description, licence), so the file's Properties window and some security tools show what it is. This is a step toward signing the program.
- Housekeeping: a stray Linux build file that had been committed to the repository by mistake was removed, and a draft code signing policy was added under `docs/`.

## 3.11.10

From the Windows retest of 3.11.9:
- "Show in folder" now asks Windows itself to open the folder with the file selected. In the sandbox the old way (starting `explorer.exe /select`) opened Home instead when NetMerge ran as administrator. If Windows cannot do it, the old way is the fallback. Not covered by an automatic test (it needs a Windows desktop), so it needs a check on Windows.

## 3.11.9

Found by running the download manager on Windows with merging on:
- A download from this computer itself (a `127.0.0.1` address, for example a local test server or a dev site) failed with "the requested address is not valid in its context" while merging was on, because the connection was tied to a network line's address. A target on this computer now ignores the line, as it should.

## 3.11.8

Fixes from running the download-manager test plan against 3.11.7:
- Taking a file off a torrent that is running (or paused) now deletes that file and any folder it leaves empty. Before, a half-filled file of the full size stayed behind and looked finished.
- A private torrent no longer offers peer exchange to the peers it talks to (it already ignored the peers they sent).
- A link from the browser that leads into your own network is refused before the browser's download is cancelled. This includes an ordinary-looking name that resolves to an inside address: before, the browser download was cancelled first and NetMerge refused afterwards, so the file was lost.
- The file preview of a `.torrent` is refused too when torrents are switched off in the download settings.
- Torrents: a log line now records when a peer is banned for sending pieces that fail the hash check.
- New tests: the upload limit holds, a peer that sends three bad pieces is banned, deselecting drops the file, a private torrent offers no peer exchange, local-network links are refused up front, a failed browser download is restarted, and a randomised stop-damage-resume stress test for torrents.

## 3.11.7

- Testing in a virtual machine: the new start option `-allow-virtual` (same as the variable `NM_ALLOW_VIRTUAL=1`) now survives the automatic restart as administrator. Windows does not pass environment variables to a program started as administrator, so the variable alone was lost and the virtual adapter was ignored again ("No internet connection found"). Without the option nothing changes.

## 3.11.6

- Fixed: a torrent could finish as "done" with wrong file content after it was paused or closed while a file was edited or deleted. Resuming trusted the saved list of finished pieces after hashing only a sample of them, so damage the sample missed was never noticed (found by the independent Windows test, reproduced with a test, then fixed). NetMerge now saves each file's size and modification time with that list; on resume every file that differs, including one that was deleted and made again, has its finished pieces hashed again and the damaged ones are fetched again. Older saved lists are checked once in full.

## 3.11.5

- For testing inside a virtual machine such as Windows Sandbox: starting NetMerge with the environment variable `NM_ALLOW_VIRTUAL=1` makes it treat virtual adapters (for example Hyper-V) as real connections. Without it nothing changes: virtual adapters are still ignored, so merging and downloads work only over real lines.

## 3.11.4

Fixes from an independent review of the download manager's code:
- A link pattern with huge numbers (for example `file[9223372036854775807-9223372036854775807].bin`) made the pattern expansion count past the biggest number, wrap around and never stop, using more and more memory. Numbers that are too large are now refused and counting is bounded. Reproduced with a test, then fixed.
- Torrents whose files would land in the same place are refused before anything is written: the same path twice, a file that is also a folder, names that differ only in capital letters, or names that become equal once forbidden letters are replaced.
- Importing a plain list of links now accepts `ftp://` and magnet lines too (not only http and https).
- Browser extension: when a link is already in the list, the browser download is no longer just cancelled. A paused or failed copy is restarted; a finished copy (you asked for the file again) becomes a new download.
- Exported lists keep links, names, folders, queues, mirrors and hashes; they do not keep file selection, connection counts, quality or speed limits.

## 3.11.3

- "Connect a browser" now explains everything in place: download buttons for the Chrome/Edge/Brave and Firefox extension files (always the latest release), the steps to add the extension by hand, a button that copies `chrome://extensions`, and then the pairing code. Before, it only said to look in the README.

## 3.11.2

Fixes from the first outside test on Windows (the 3.11.1 build was never published; its changes are included here):
- "Add with options": the connection count you chose was ignored (it was saved as Automatic). Fixed, with a test.
- Dialogs: the Tab key could leave a dialog and press buttons on the page behind it. The page behind is now locked while a dialog is open, Tab stays inside, Esc closes, and focus returns to where you were.
- Dialogs on a phone-width screen no longer clip the password box or the connection list.
- When NetMerge restarts itself as administrator, a folder with spaces in its path (for example `-root "C:\Users\Jo Smith\x"`) was cut at the first space, so it used the wrong folder and could not install the network engine ("cannot find the path"). The path now stays in one piece, and the engine installer reports exactly which folder it could not create.
- Test fixes (no change for users): tests that fake network adapters or use a Unix shell stand-in for ffmpeg are skipped on Windows; the fake-ffmpeg HLS test now runs ffmpeg in the output folder; the speed test for 5000 items uses the best of ten runs.

## 3.11.0

A full audit of the download manager (see `docs/download-manager-audit.md`), and everything on its list is done.

Fixes:
- A torrent never reuses an existing folder when "replace" is the file-exists rule.
- Files you did not choose in a torrent are never created (no empty files).
- Resuming a torrent notices files that were changed or deleted in the meantime and re-checks them.
- The torrent file list is no longer sent with every refresh, only when you open Properties.
- Long file paths work on Windows. Torrent files get the "downloaded from the internet" mark.
- Trackers are told when a torrent is paused or removed.
- Audio-only streams are saved as .m4a; deleting a finished stream also deletes its separate sound file.
- The browser extension does not list media from private windows.

New:
- Torrent settings: a switch for torrents, a switch for sharing while downloading, an upload speed limit. Uploaded amount and ratio on rows and in Properties (peers, trackers, piece size).
- A dialog for .torrent files: choose files and folder before they start.
- Quality choice for HLS and DASH streams in the add dialog.
- The link grabber finds magnet and .torrent links.
- Select several downloads: pause, resume, remove, move to a queue. Ctrl+A, Delete, Esc. Paste a link anywhere on the page to fill the add box. A speed graph. Settings show whether ffmpeg was found.

## 3.10.1

Download manager fixes found while testing the pages in a browser:
- The segment bar (progress of the parts of a file) crashed the Downloads page while a split download was running; the server sent the list in a form the page could not read. Fixed.
- Starting a torrent could freeze the download list (it asked for the connections while holding its own lock). Fixed, with a test.
- Torrent Properties no longer show mirrors and "change link", which do not apply.
- More tests: hostile peers (garbage messages), fuzzing of the torrent/magnet readers, no leftover background work after a torrent ends.

## 3.10.0

Download manager, streams:
- **DASH** (`.mpd`) videos: segment templates (number and timeline), segment lists and single-file tracks; best picture and sound are chosen.
- **Separate sound track** (HLS and DASH): picture and sound are downloaded one after the other over all lines and joined into one `.mp4` when `ffmpeg` is found (PATH, or next to NetMerge). Without ffmpeg both files are kept and the list says so.
- **Browser extension:** the popup lists the videos, sounds and streams the current page loaded, with a Download button. It sees only sites you allowed with "Allow for all sites", keeps nothing on disk, and ignores stream parts, tiny files and addresses in your own network.
- **Extension:** a list of file types that are always sent whatever their size (for example pdf).
- Torrents: peers and trackers on this PC or in the local network are never contacted for torrents added from a web page; link-local and multicast addresses are never contacted.
- Not supported: live streams, DRM, DASH with several periods.

## 3.9.0

Download manager: **torrents** (own BitTorrent client, part of the separate download module, off unless the manager is on):
- Add a **magnet link**, a link to a **.torrent file**, or choose / drop a .torrent file. The description of a magnet link is fetched from peers (BEP 9) and kept, so it resumes without peers.
- Peers are found through HTTP and UDP trackers, the DHT and peer exchange. Every connection leaves through one of your lines; peers are spread over the lines by what each line can carry, so the lines add up like for any other download.
- Rarest-first piece picking, every piece checked against its hash, bad pieces fetched again, peers that send bad data are dropped and banned, end-game for the last pieces, resume after a restart (also checks files that are already in the folder).
- Choose which files of a torrent to download (Properties). Torrents get their own category folder.
- The browser extension's right-click menu also takes magnet links.
- Not included yet: incoming connections, encrypted connections (MSE), uTP, and seeding after the download is complete (uploads happen only while downloading, never on a mobile line).

## 3.8.0

Download manager, IDM-style features:
- **Queues**: several named queues, each with its own hours, days of the week, number of downloads at once, and a pause switch. A running download stops when its queue closes and continues when it opens.
- **Folders**: a folder for each file type, and a folder for each website. What to do when a file with that name exists: keep both, replace, or skip.
- **Add with options**: user name and password for protected links (also `ftp://user:pass@host/…` and `http://user:pass@host/…`; the password is never kept in the link or shown), mirrors (other addresses of the same file, tried when the first fails), connections per line, queue, checksum.
- **Change link**: a link that expired can be replaced and the progress is kept.
- **Properties** of each download: details, log of what happened, parts-of-the-file bar, queue, mirrors.
- **Link patterns**: `photo[001-120].jpg`, `[a-f]`, `[1-100:5]` add many links at once.
- **Find links on a web page** and choose which files to download.
- **Save / load the list** (and load a plain text file of links).
- Search, sort and filter by queue; optional program to run after each download (for example a virus scanner, off by default); notifications can be switched off.
- **FTP** (`ftp://`): own client, passive mode, resume, several connections over all lines. Encrypted FTP (`ftps://`) is not supported yet.

## 3.7.0

Download manager speed (measured on a loopback test server before → after):
- Reading from the network and writing to the disk now overlap, with reusable buffers and no extra copy: 549 → about 630 MB/s on four unthrottled lines.
- Big files open 8 connections per line at once instead of climbing one by one (a server that gives each connection 2 MB/s: 6.1 s → 3.2 s for 48 MB).
- A connection that is far slower than what the line normally gets (servers often throttle single connections) is replaced and continues where it stopped (96 MB with every 8th connection throttled: 41 s → 7 s).

## 3.6.0

- The download manager is now a separate module (`dm/`) and is **off by default**. Turn it on in Settings → Download manager. While it is off it starts nothing, reads and writes no files, shows no Downloads page and does not answer the browser extension (which then says the manager is off), so it cannot clash with another download manager.
- It cannot affect the product: it imports nothing from NetMerge, talks to it through one adapter file, and its crashes are caught inside the module.
- The Downloads page now loads only when the manager is on.
- Upgrading: if you used the old built-in downloads, turn the manager on once; your list and settings are kept.

## 3.5.0
Audit for any mix of connections (two Wi-Fi, two Wi-Fi + LAN, three LANs, a LAN swapped for a second Wi-Fi):
- Fixed: usage could jump by up to 4 GB when the adapter behind a connection name changed (a USB adapter plugged in again, a cable moved to another adapter).
- Fixed: downloads kept using an old address after a Wi-Fi reconnected or got a new address, and failed until they were restarted. The address is now read each time a connection is opened.
- Fixed: with the built-in DNS on, downloads, the speed test, health checks and the internet-address lookup could be sent to made-up addresses and fail. Names are now asked again out of the connection itself when that happens.
- A line set to "only when the others are busy" or "backup" is now respected by downloads too (and still listed in the downloads settings).
- The learned speed of a connection is remembered per adapter, so a different adapter that ends up with the same name starts fresh.
- New: "Forget it" on a connection that is no longer plugged in (for example the LAN after moving to a second Wi-Fi). It also fixes the rules and settings that pointed at it.

## 3.4.1
- Fixed: the Downloads page could show up empty (only the title) when no browser had been connected yet.

## 3.4.0
- Downloads: **video streams** (HLS, ".m3u8" links). The many small parts of a stream are fetched over all your connections at once, decrypted when the stream uses plain AES-128, and joined into one video file (.ts, or .mp4 for fragmented streams). The best quality is chosen automatically, finished parts are kept when you pause or restart, and the "add" window shows the stream's length and quality.
- Streams NetMerge cannot take are refused with a clear message: live streams, copy-protected (DRM) streams, streams with sound in a separate part, and DASH (".mpd").

## 3.3.0
- New: **browser extension** for Chrome, Edge, Brave and Firefox. Big downloads are handed to NetMerge automatically (5 MB and more, changeable), right-click any link for "Download with NetMerge", and your browser keeps everything NetMerge should not take (small files, private windows, local addresses, sites you choose). If NetMerge is not running the browser just downloads as before.
- Connect a browser in **Downloads → Download settings** with a one-time code. Tokens are stored hashed, only extensions (not web pages) can use the connection, wrong codes are limited, and each browser can be disconnected. The extension files come with every release.

## 3.2.0
- Downloads hardening: a crash or power cut at any moment no longer risks a damaged file (the next start finishes it correctly), damaged resume files are ignored and the download starts over, and a full disk is reported before the download starts.
- Downloads give up with a clear message when every line is down for a while instead of waiting forever, huge files use larger pieces, link secrets (tokens in the address) are hidden from error messages, and saved cookies are removed once a download finishes.
- The list holds up to 5,000 downloads and stays fast. Idle connections are closed when a download ends.

## 3.1.0
- Downloads: queue order (up, down, first), speed limits (all downloads, per line, per download, changeable while running), choose which lines downloads may use, start at a set time, only download at certain hours, a checksum check (SHA-256, SHA-1, MD5) with a clear result, and a warning when a link is already in the list.
- Calls: while a meeting runs, downloads keep off the call's line (or pause, your choice). Presets now steer downloads: Gaming pauses them, Work slows them, Max speed leaves them alone.
- "When everything is finished": sleep or shut down the PC after the last download (a shutdown gives one minute to cancel). Download settings are part of backup and restore.
- Friendlier error messages for downloads, with the technical text on hover.

## 3.0.0
- New: **Downloads**. Paste a link and NetMerge splits the file into pieces and downloads them over all your connections at once. Fast lines take more pieces, a line that fails is simply skipped, and the file resumes where it stopped after a pause, a crash or a restart.
- Safe by default: websites that cannot be split (or that only accept one address per file) are downloaded over one line automatically, the mobile line is not used unless you allow it, links that lead into your own network are refused, and a file is only finished when its size is right.
- Downloads page: add one or many links, check what a link is before adding it, progress with the share of each connection, pause, resume, retry, open, show in folder, categories and folders, search and filters, drag a link onto the window, tray notification when a file finishes. Overview shows a "Downloading now" card.

## 2.7.0
- New DNS page: choose Windows default (still the default), Cloudflare, Google, Quad9, OpenDNS, AdGuard or your own servers, optionally encrypted (DNS-over-HTTPS). Company/VPN domains can be kept on the Windows DNS.
- "Find the best DNS" test: sends real lookups through every connection to each provider, times them, flags servers that redirect unknown names, and recommends one. Nothing changes until you press Use this.
- Safety: if the chosen servers stop answering, or the engine will not start with them, NetMerge returns to the Windows DNS by itself and says so. Old "built-in DNS" setting keeps working as "NetMerge built-in".
- Backup/restore include the DNS choice.

## 2.6.0
- Overview cards in plain language: "Share of the work", "When to use this line" (Always / Only when the others are busy / Only if the others fail) with a one-line explanation of the current choice, "internet address" instead of "public IP".
- New History page: connection changes (plugged, unplugged, back), outages, presets, merging started and stopped, grouped by day with Problems and Changes filters. Saved on disk (last 500 events) and kept across restarts. "See all" on the Overview opens it.

## 2.5.2
- Settings reorganised: "Everyday" and "Updates and backup" first, rarely needed options folded into "Advanced". Every option says what it does, what happens if you change it, and what is recommended.
- Protection page explains that it is only for special cases and marks each box "Only if needed".
- The separate "Normal" preset is gone: the "Default · my settings" card covers it.

## 2.5.1
- Presets page starts with a "Default · my settings" card: your own settings from before any preset, one click to return to them.

## 2.5.0
- Presets page: Normal, Work from home, Gaming, Max speed, Travel / limited data and Safe browsing, each one click. A preset adds to your settings (your own app rules always win) and "Back to my settings" undoes it.
- Save your current settings as your own preset (up to 12).
- Schedule: switch to a preset between two times (also over midnight) and back afterwards.

## 2.4.1
- Every 10 seconds NetMerge checks that the engine's slots match the split it set, and sets them again (with a line in the log) if they differ.
- Learned line speeds start fresh: values inflated by earlier false spikes are discarded once.

## 2.4.0
- Calls protection now keeps downloads off the call's line: meeting apps use a dedicated CALL line (the steadiest one, moved only when clearly needed) and new connections of other apps steer away from it while a call is running.
- Fixed: the engine could start while a crash-prone driver (AdGuard) was loaded and was stopped a moment later.
- Speed readings taken right after a stall of the sampler are no longer shown (periodic false spikes); stalls are written to the log.
- A line that is far slower or poorer than the others shows a one-click "Use it only when busy" hint.
- Usage page: "Last 7 days" card (total, daily average, busiest day, change on the week before).

## 2.3.3
- Setup guide names the real number of connections found (it said "Two connections found" while listing three).

## 2.3.2
- Speeds on the connection cards are measured between the real counter readings, so they no longer jump to 200+ Mbps and back to zero when the engine answers slowly.
- The window keeps updating every second even when the engine's connection list is slow; the status check no longer waits for the service check.

## 2.3.1
- A new or slow connection (a weak mobile signal) no longer takes a big share of new connections: unknown lines start at a quarter of the best line, laggy or poor lines get less, and a line far slower than the best one stands by instead of slowing pages down.

## 2.3.0
- Sleep and resume: after the PC wakes up, NetMerge re-checks every connection and refreshes addresses and the engine.
- Quality score for each connection (loss, jitter, delay from the last 30 checks).
- Recent activity on the Overview page: what NetMerge changed and why.
- Captive portal detection: a hotel or café Wi-Fi that needs a sign-in page is flagged instead of counted as working.
- Protect calls and meetings: Teams, Zoom, Discord, Skype, Slack, WhatsApp, Webex and Meet stay on one steady line (your own app rules win; switch off in Settings). It does not stop a busy download from filling the line.
- Last 24 hours: speed graph per connection, saved across restarts.
- Back up and restore settings (no passwords).
- First-run setup guide (can be reopened from Settings).

## 2.2.2
- After an update or restart the open window reloads itself, so it never shows an old page or a stale "Lost contact" message.
- The updater waits a little longer before starting the new version.

## 2.2.1
- Connection cards: the details are laid out in a fixed grid and the "Share of new connections" and "Use this line" rows line up across cards, whatever the data length.

## 2.2.0
- Link roles: set a line to "Always", "Only when the others are busy" or "Backup: only if the others fail" on its card on the Overview page.
- Warning when two lines show the same public address (same provider or router), because merging them cannot add speed.
- Diagnostics: one click in Settings saves a zip with logs, settings (without passwords) and a summary.
- Overview status line shows standby lines and provider warnings.
- Removed a personal default bypass address from new installs.

## 2.1.1
- First release delivered through the in-app updater (no changes to merging).

## 2.1.0
- Smart connection dispatcher that spreads each burst of new connections over all your lines.
- Usage tab: daily download and upload for every connection, monthly allowance, usage forecast.
- Share tab: share the merged connection with a phone by scanning a QR code; connected devices with names.
- Overview status line, tray icon, Windows "Public network" warning for sharing.
- Update notifications: NetMerge checks GitHub for new versions and installs them on request.
- First start downloads the network engine by itself.
- Fixes: ARP parsing on non-English Windows, dead speed-test servers removed, hidden window polls less, log size cap.
