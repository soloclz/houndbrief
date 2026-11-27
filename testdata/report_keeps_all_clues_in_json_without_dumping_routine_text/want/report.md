# BloodHound offline analysis

## Input notes

- local-group collection was attempted on 0/1 computers; the missing CanRDP/CanPSRemote/ExecuteDCOM edges are unknown, not absent

## Kerberoastable candidates

- No candidates identified in the saved collection.

## AS-REP roastable candidates

- No candidates identified in the saved collection.

## Domain and Enterprise Admin group SIDs

- DOMAIN ADMINS@TEST.LOCAL [S-1-5-21-1-1-1-512] (RID 512) [group source: [t\_groups.json](../input/t_groups.json)]

## DCSync grant combinations

- Grants are combined within each domain through recorded membership; verify effective access and deny ACEs.
- SRVADMINS@TEST.LOCAL -&gt; TEST.LOCAL; grants: SRVADMINS@TEST.LOCAL:GetChanges [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[2]]; SRVADMINS@TEST.LOCAL:GetChangesAll [source: [t\_domains.json](../input/t_domains.json):S-1-5-21-1-1-1:Aces[3]]

## Historical or unresolved ACL principals

- These ACEs do not establish an active principal; check the SID and collection scope.
- S-1-5-21-1-1-1-1003 [S-1-5-21-1-1-1-1003] (unresolved principal) --GenericAll--&gt; SRVADMINS@TEST.LOCAL [S-1-5-21-1-1-1-1622] [source: [t\_groups.json](../input/t_groups.json):S-1-5-21-1-1-1-1622:Aces[0]]

## Recorded local access

- WS01.TEST.LOCAL AdminTo: recorded S-1-5-21-1-1-1-1001 [[t\_computers.json](../input/t_computers.json):S-1-5-21-1-1-1-2001:LocalGroups[0]]
