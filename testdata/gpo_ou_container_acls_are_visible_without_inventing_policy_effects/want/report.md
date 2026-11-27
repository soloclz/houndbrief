# BloodHound offline analysis

## Input notes

- local-group collection was attempted on 0/1 computers; the missing CanRDP/CanPSRemote/ExecuteDCOM edges are unknown, not absent

## Kerberoastable candidates

- alice [S-1-5-21-1-1-1-1001] (enabled=True, admincount=False): SPN account: review the long-term key and service use (serviceprincipalnames=["MSSQLSvc/db"]) [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1001:Properties.serviceprincipalnames]

## AS-REP roastable candidates

- bob [S-1-5-21-1-1-1-1002] (enabled=None, admincount=None): pre-authentication disabled: review the account password (dontreqpreauth=true) [source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1002:Properties.dontreqpreauth]

## Domain and Enterprise Admin group SIDs

- DOMAIN ADMINS@TEST.LOCAL [S-1-5-21-1-1-1-512] (RID 512) [group source: [t\_groups.json](../input/t_groups.json)]

## DCSync grant combinations

- Grants are combined within each domain through recorded membership; verify effective access and deny ACEs.
- alice -&gt; TEST.LOCAL; grants: alice:GetChanges [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[0]]; alice:GetChangesAll [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[1]]
- SRVADMINS@TEST.LOCAL -&gt; TEST.LOCAL; grants: SRVADMINS@TEST.LOCAL:GetChanges [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[2]]; SRVADMINS@TEST.LOCAL:GetChangesAll [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[3]]

## Object control

```text
dave
├── GenericWrite → carol [1]
│   └── GenericAll → SRVADMINS@TEST.LOCAL [2]
├── GenericAll → POLICY@TEST.LOCAL [container: TEST-containers] [3]
├── GenericAll → POLICY@TEST.LOCAL [gpo: TEST-gpos] [4]
└── GenericAll → POLICY@TEST.LOCAL [ou: TEST-ous] [5]

alice
└── ForceChangePassword → bob [6]
```

- [1] carol [user]: Source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1003:Aces[0]
- [2] SRVADMINS@TEST.LOCAL [group]: Source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-1622:Aces[0]
- [3] POLICY@TEST.LOCAL [container: TEST-containers] [container]: Source: [t\_containers.json](../input/t_containers.json):TEST-containers:Aces[0]
- [4] POLICY@TEST.LOCAL [gpo: TEST-gpos] [gpo]: Effective policy changes require the applicable GPO content and filtering. Source: [t\_gpos.json](../input/t_gpos.json):TEST-gpos:Aces[0]
- [5] POLICY@TEST.LOCAL [ou: TEST-ous] [ou]: Control of the OU object does not establish control of its children. Source: [t\_ous.json](../input/t_ous.json):TEST-ous:Aces[0]
- [6] bob [user]: Source: [t\_users.json](../input/t_users.json):S-1-5-21-1-1-1-1002:Aces[0]

## Privileged memberships

- bob --MemberOf--&gt; DOMAIN ADMINS@TEST.LOCAL [source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-512:Members[0]]

## Principals reaching Domain Admins

- Recorded ACL and membership path; verify effective rights and each operation.
- alice (2 hops): alice --ForceChangePassword--&gt; bob --MemberOf--&gt; DOMAIN ADMINS@TEST.LOCAL

## Principals reaching high-value targets

- Recorded ACL and membership path; verify effective rights and each operation.
- carol (1 hops): carol --GenericAll--&gt; SRVADMINS@TEST.LOCAL
- dave (2 hops): dave --GenericWrite--&gt; carol --GenericAll--&gt; SRVADMINS@TEST.LOCAL

## Recorded local access

- WS01.TEST.LOCAL AdminTo: recorded alice [[t\_computers.json](../input/t_computers.json):S-1-5-21-1-1-1-2001:LocalGroups[0]]
