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
dave
└── GenericWrite → carol [1]
    └── GenericAll → SRVADMINS@TEST.LOCAL [2]
```

- [1] carol [user]: Source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1003:Aces[0]
- [2] SRVADMINS@TEST.LOCAL [group]: Source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-1622:Aces[0]

## Historical or unresolved ACL principals

- These ACEs do not establish an active principal; check the SID and collection scope.
- S-1-5-21-9-9-9-1001 [S-1-5-21-9-9-9-1001] (unresolved principal) --GenericAll--&gt; DOMAIN ADMINS@TEST.LOCAL [S-1-5-21-1-1-1-512] [source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-512:Aces[1]]

## Deleted principals with recorded paths to important targets

- Historical chains only. An ACE may matter through SID history; old membership requires restored, effective membership. Verify current rights.
- bob [S-1-5-21-1-1-1-1002] (deleted) --GenericAll [source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-512:Aces[0]]--&gt; DOMAIN ADMINS@TEST.LOCAL [well-known-high-value-rid; 1 edges; ace]; recorded inbound control: alice --ForceChangePassword [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1002:Aces[0]]--&gt;

## Principals reaching high-value targets

- Recorded ACL and membership path; verify effective rights and each operation.
- carol (1 hops): carol --GenericAll--&gt; SRVADMINS@TEST.LOCAL
- dave (2 hops): dave --GenericWrite--&gt; carol --GenericAll--&gt; SRVADMINS@TEST.LOCAL

## Recorded local access

- WS01.TEST.LOCAL AdminTo: recorded alice [[t\_computers.json](../input/t_computers.json):S-1-5-21-1-1-1-2001:LocalGroups[0]]
