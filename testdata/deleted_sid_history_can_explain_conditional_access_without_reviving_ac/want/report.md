# BloodHound offline analysis

## Input notes

- local-group collection was attempted on 0/1 computers; the missing CanRDP/CanPSRemote/ExecuteDCOM edges are unknown, not absent

## Kerberoastable candidates

- alice [S-1-5-21-1-1-1-1001] (enabled=True, admincount=False): SPN account: review the long-term key and service use (serviceprincipalnames=["MSSQLSvc/db"]) [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1001:Properties.serviceprincipalnames]

## AS-REP roastable candidates

- No candidates identified in the saved collection.

## Domain and Enterprise Admin group SIDs

- DOMAIN ADMINS@TEST.LOCAL [S-1-5-21-1-1-1-512] (RID 512) [group source: [t\_groups.json](../input/t_groups.json)]

## DCSync grant combinations

- Grants are combined within each domain through recorded membership; verify effective access and deny ACEs.
- alice -&gt; TEST.LOCAL; grants: alice:GetChanges [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[0]]; alice:GetChangesAll [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[1]]
- SRVADMINS@TEST.LOCAL -&gt; TEST.LOCAL; grants: SRVADMINS@TEST.LOCAL:GetChanges [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[2]]; SRVADMINS@TEST.LOCAL:GetChangesAll [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[3]]

## Object control

```text
carol
├── GenericAll → DOMAIN ADMINS@TEST.LOCAL [1]
└── GenericAll → SRVADMINS@TEST.LOCAL [2]
```

- [1] DOMAIN ADMINS@TEST.LOCAL [group]: Source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-512:Aces[0]
- [2] SRVADMINS@TEST.LOCAL [group]: Source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-1622:Aces[0]

## Deleted principals with recorded paths to important targets

- Historical chains only. An ACE may matter through SID history; old membership requires restored, effective membership. Verify current rights.
- bob [S-1-5-21-1-1-1-1002] (deleted) --GenericWrite [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1003:Aces[0]]--&gt; carol --GenericAll [source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-1622:Aces[0]]--&gt; SRVADMINS@TEST.LOCAL [dcsync-on-domain; 2 edges; ace]; SID history on: dave [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1004:HasSIDHistory[0]]; recorded inbound control: alice --ForceChangePassword [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1002:Aces[0]]--&gt;
- bob [S-1-5-21-1-1-1-1002] (deleted) --GenericWrite [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1003:Aces[0]]--&gt; carol --GenericAll [source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-512:Aces[0]]--&gt; DOMAIN ADMINS@TEST.LOCAL [domain-admins-group; 2 edges; ace]; SID history on: dave [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1004:HasSIDHistory[0]]; recorded inbound control: alice --ForceChangePassword [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1002:Aces[0]]--&gt;

## Principals reaching Domain Admins

- Recorded ACL and membership path; verify effective rights and each operation.
- carol (1 hops): carol --GenericAll--&gt; DOMAIN ADMINS@TEST.LOCAL

## Conditional routes to high-value targets

- One minimum-transition candidate per starting principal; verify every prerequisite and source in JSON.
- dave [S-1-5-21-1-1-1-1004] --HasSIDHistory--&gt; bob --GenericWrite--&gt; carol --GenericAll--&gt; SRVADMINS@TEST.LOCAL [target: S-1-5-21-1-1-1-1622; verify each transition in JSON]
- dave [S-1-5-21-1-1-1-1004] --HasSIDHistory--&gt; bob --GenericWrite--&gt; carol --GenericAll--&gt; DOMAIN ADMINS@TEST.LOCAL [target: S-1-5-21-1-1-1-512; verify each transition in JSON]

## Recorded local access

- WS01.TEST.LOCAL AdminTo: recorded alice [[t\_computers.json](../input/t_computers.json):S-1-5-21-1-1-1-2001:LocalGroups[0]]

## Recorded SID history

- dave -&gt; historical SID bob [[t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1004:HasSIDHistory[0]]
- Historical SID grants are not the historical account credential or its current group memberships.
