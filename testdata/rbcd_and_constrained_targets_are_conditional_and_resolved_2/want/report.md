# BloodHound offline analysis

## Input notes

- local-group collection was attempted on 0/1 computers; the missing AdminTo/CanRDP/CanPSRemote/ExecuteDCOM edges are unknown, not absent

## Kerberoastable candidates

- alice [S-1-5-21-1-1-1-1001] (enabled=True, admincount=False): SPN account: review the long-term key and service use (serviceprincipalnames=["MSSQLSvc/db"]) [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1001:Properties.serviceprincipalnames]

## AS-REP roastable candidates

- bob [S-1-5-21-1-1-1-1002] (enabled=None, admincount=None): pre-authentication disabled: review the account password (dontreqpreauth=true) [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1002:Properties.dontreqpreauth]

## Delegation settings

- A recorded delegation setting identifies a boundary to verify; it does not establish a usable route.
- Constrained delegation: alice -&gt; target objects: WS01.TEST.LOCAL [S-1-5-21-1-1-1-2001], outside.test [not in collection]
- AllowedToAct on WS01.TEST.LOCAL [S-1-5-21-1-1-1-2001]: dave [S-1-5-21-1-1-1-1004] [source: [t\_computers.json](../input/t_computers.json)]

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

## Privileged memberships

- bob --MemberOf--&gt; DOMAIN ADMINS@TEST.LOCAL [source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-512:Members[0]]

## Principals reaching high-value targets

- Recorded ACL and membership path; verify effective rights and each operation.
- carol (1 hops): carol --GenericAll--&gt; SRVADMINS@TEST.LOCAL
- dave (2 hops): dave --GenericWrite--&gt; carol --GenericAll--&gt; SRVADMINS@TEST.LOCAL

## Conditional routes to high-value targets

- One minimum-transition candidate per starting principal; verify every prerequisite and source in JSON.
- alice [S-1-5-21-1-1-1-1001] --AllowedToDelegate--&gt; WS01.TEST.LOCAL --HasSession--&gt; bob --MemberOf--&gt; DOMAIN ADMINS@TEST.LOCAL [target: S-1-5-21-1-1-1-512; verify each transition in JSON]
- dave [S-1-5-21-1-1-1-1004] --AllowedToAct--&gt; WS01.TEST.LOCAL --HasSession--&gt; bob --MemberOf--&gt; DOMAIN ADMINS@TEST.LOCAL [target: S-1-5-21-1-1-1-512; verify each transition in JSON]

## Recorded local access

- WS01.TEST.LOCAL AdminTo: invalid  [[t\_computers.json](../input/t_computers.json):S-1-5-21-1-1-1-2001:LocalGroups[0]]

## Recorded sessions

- A recorded session does not establish a current session or available credential material.
- WS01.TEST.LOCAL Sessions: recorded (1 entries) bob [[t\_computers.json](../input/t_computers.json):S-1-5-21-1-1-1-2001:Sessions]
