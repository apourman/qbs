# Changelog

## [0.76.0](https://github.com/apourman/qbs/compare/v0.75.0...v0.76.0) (2026-12-30)


### Features

* **app:** remove a project from the qbs app and bring it back ([#366](https://github.com/apourman/qbs/issues/366)) ([fd91ea4](https://github.com/apourman/qbs/commit/fd91ea4c57c74ebb8139b4cfa8dee6e6886196cb))
* **app:** say when the skills are older than qbs ([#373](https://github.com/apourman/qbs/issues/373)) ([9b2ecbc](https://github.com/apourman/qbs/commit/9b2ecbc15239b6e1afd03e3f2bf6b9c5f7675d28))
* **app:** say when the Windows window is older than qbs ([#372](https://github.com/apourman/qbs/issues/372)) ([357c26b](https://github.com/apourman/qbs/commit/357c26b98eeff733d4718b362460f4f818c84e26))
* **app:** show the version that is running and an update that waits ([#370](https://github.com/apourman/qbs/issues/370)) ([a42dfed](https://github.com/apourman/qbs/commit/a42dfedcf8a2c2254a4677bb2456feb3a7d2499a))
* **backlog-dispatch:** prepare a list and a goal prompt, and start on a paste or "go" ([#381](https://github.com/apourman/qbs/issues/381)) ([a9b2133](https://github.com/apourman/qbs/commit/a9b21337db86a55ac9f470bccbdc7379750db1dd))
* **ship-staged:** begin each release with what is new in plain words ([#369](https://github.com/apourman/qbs/issues/369)) ([16c6051](https://github.com/apourman/qbs/commit/16c60512dc412b315efd204aa8fd8e4966258d73))
* **update:** bring the page back by itself after an update ([#382](https://github.com/apourman/qbs/issues/382)) ([fbe3c52](https://github.com/apourman/qbs/commit/fbe3c521b4ef9a69da1949798bdd99a7704f4e03))
* **update:** check for updates in the app ([#379](https://github.com/apourman/qbs/issues/379)) ([81f72c6](https://github.com/apourman/qbs/commit/81f72c6d8f4b90ebabafa8815b6e71e4afbabe72))
* **update:** update qbs with one button in the app ([#380](https://github.com/apourman/qbs/issues/380)) ([6ed81a9](https://github.com/apourman/qbs/commit/6ed81a9689565dde125a1eebe5debd1283b21b06))
* **update:** update the skills, agents and instructions with qbs ([#375](https://github.com/apourman/qbs/issues/375)) ([6e015f0](https://github.com/apourman/qbs/commit/6e015f0197e1faea22951666b8afbb29e5d5c548))
* **update:** update the Windows window with qbs update ([#377](https://github.com/apourman/qbs/issues/377)) ([9888550](https://github.com/apourman/qbs/commit/98885504b587d90b5a0247e2a93b09da24ea40f2))


### Bug Fixes

* **app:** say what is left after an update that failed in part ([#383](https://github.com/apourman/qbs/issues/383)) ([8241f59](https://github.com/apourman/qbs/commit/8241f59117386c0f19d32afd15b3dbcdf42849e2))
* **skills:** ask before qbs sync replaces a skill you changed ([#371](https://github.com/apourman/qbs/issues/371)) ([e9e3833](https://github.com/apourman/qbs/commit/e9e3833886cfe4b6e0c05ab5cab12bba1939416b))
* **skills:** say that edits to agent files and shared instructions are replaced ([#374](https://github.com/apourman/qbs/issues/374)) ([9518d74](https://github.com/apourman/qbs/commit/9518d74cb4c11cd86408318284ccf25344c7b96f))
* **update:** name the changed copies of imported skills ([#376](https://github.com/apourman/qbs/issues/376)) ([c8c026f](https://github.com/apourman/qbs/commit/c8c026f0a5c5e3537a8aa42d584493c84b41ba9b))
* **update:** name the Windows window after an update with sudo ([#378](https://github.com/apourman/qbs/issues/378)) ([f6753fe](https://github.com/apourman/qbs/commit/f6753fe006b31b117f60e852b79d54657340eacd))

## [0.75.0](https://github.com/apourman/qbs/compare/v0.74.0...v0.75.0) (2026-12-29)


### Features

* **app:** give another program one address that opens qbs ([#354](https://github.com/apourman/qbs/issues/354)) ([0f03926](https://github.com/apourman/qbs/commit/0f039268425df7ae4f84b724b6c8fb53fc78d99e))
* **app:** install the Windows window with qbs app --icon ([#361](https://github.com/apourman/qbs/issues/361)) ([59e3c1f](https://github.com/apourman/qbs/commit/59e3c1feb1ec8aa475c8a8867f0b6a13dab983be))
* **release:** hold the Windows window in every release ([#356](https://github.com/apourman/qbs/issues/356)) ([5eeb5e7](https://github.com/apourman/qbs/commit/5eeb5e7d5905a0267db669501686c8b41a6962aa))
* **window:** end every click in a working page or a sentence that says why ([#358](https://github.com/apourman/qbs/issues/358)) ([d6f3c32](https://github.com/apourman/qbs/commit/d6f3c32f973875918c55efd5fb6bb274f6a13454))
* **window:** open links to other sites in the usual browser ([#357](https://github.com/apourman/qbs/issues/357)) ([119cb84](https://github.com/apourman/qbs/commit/119cb841f21b3d0464eb8a0677c4059e5c64e319))
* **window:** show qbs in one Windows window of its own ([#355](https://github.com/apourman/qbs/issues/355)) ([d53ed10](https://github.com/apourman/qbs/commit/d53ed1082f0aa7196aa6266db6c843c1ae88ee9e))


### Bug Fixes

* **ci:** run the Windows check when contracts/window-start.md changes ([#362](https://github.com/apourman/qbs/issues/362)) ([7f562f0](https://github.com/apourman/qbs/commit/7f562f00fc83d356d9a30fb750a0a7e863b07337))
* **window:** ask a hung start again and reopen a page that failed to load ([#359](https://github.com/apourman/qbs/issues/359)) ([4b77750](https://github.com/apourman/qbs/commit/4b777507d9d929bbe71116bf2d140e1d78867326))
* **window:** follow links in the Windows window as a browser does ([#363](https://github.com/apourman/qbs/issues/363)) ([78c0f5f](https://github.com/apourman/qbs/commit/78c0f5fc7fa16806fe27253045aafcdcb68b0a0a))
* **window:** open any folder name alike in sh, bash, zsh and fish ([#360](https://github.com/apourman/qbs/issues/360)) ([63e47d4](https://github.com/apourman/qbs/commit/63e47d454fa1a538510c50a72e59b7cd023e671d))

## [0.74.0](https://github.com/apourman/qbs/compare/v0.73.0...v0.74.0) (2026-12-28)


### Features

* **backlog-dispatch:** work a tag, kind, area or spec like a goal ([#350](https://github.com/apourman/qbs/issues/350)) ([a00726a](https://github.com/apourman/qbs/commit/a00726ad07c936c7baedaedc5e45d51f079bb116))


### Bug Fixes

* **backlog-dispatch:** keep a meeting's spec local, and leave out items not cleared for work ([#352](https://github.com/apourman/qbs/issues/352)) ([7e2262e](https://github.com/apourman/qbs/commit/7e2262ee5f60a76ff3e78135b6236abbb5bdc442))

## [0.73.0](https://github.com/apourman/qbs/compare/v0.72.0...v0.73.0) (2026-12-28)


### Features

* **3d-asset-pipeline:** check a set of assets together, not only one ([#327](https://github.com/apourman/qbs/issues/327)) ([b75ceb6](https://github.com/apourman/qbs/commit/b75ceb6d229c124f84ca11ec1cd67218e2b656c2))
* **3d-asset-pipeline:** make matched crops of picture and game with one command ([#308](https://github.com/apourman/qbs/issues/308)) ([b1a7a8b](https://github.com/apourman/qbs/commit/b1a7a8b8bfd20123b2e34b14b8238ad343ef100f))
* **3d-asset-pipeline:** measure isometric pictures over a rough shape, and check outlines ([#325](https://github.com/apourman/qbs/issues/325)) ([85d4d90](https://github.com/apourman/qbs/commit/85d4d904b80a58e3d457c86c628815a6b917db7c))
* **3d-asset-pipeline:** measure sizes from the picture instead of guessing them ([#293](https://github.com/apourman/qbs/issues/293)) ([221305f](https://github.com/apourman/qbs/commit/221305f4f6d49f17e63ad3764856598df4bc3220))
* **agents:** retire the implementer and merger agents ([#292](https://github.com/apourman/qbs/issues/292)) ([75da821](https://github.com/apourman/qbs/commit/75da821679d5bcde1559ffc91bc0d441cba2df47))
* **app:** say at start that the Windows browser is refused under consomme networking ([#323](https://github.com/apourman/qbs/issues/323)) ([3543a77](https://github.com/apourman/qbs/commit/3543a7754fbc7e79e05f16c2a263dc5f6fb52803))
* **app:** tell whoever starts qbs from its icon why the window stays empty ([#328](https://github.com/apourman/qbs/issues/328)) ([3fde634](https://github.com/apourman/qbs/commit/3fde634da9a5d8ffaf85ee6ca4a07a667ce66dbb))
* **backlog-dispatch:** restart an unfinished dispatch after a limit, a crash or a reboot ([#331](https://github.com/apourman/qbs/issues/331)) ([67175bc](https://github.com/apourman/qbs/commit/67175bccd5e4cb692172256c5e965e38ae6a62ed))
* **backlog-dispatch:** run a list unattended, with one shared brief, a script for closing edits and worktrees, and its own pace ([#330](https://github.com/apourman/qbs/issues/330)) ([b4590c9](https://github.com/apourman/qbs/commit/b4590c9a7fb399a8f6fe929b2868ed607ab4bcb4))
* **backlog-dispatch:** send questions and approvals to a board meeting instead of the user ([#320](https://github.com/apourman/qbs/issues/320)) ([087356a](https://github.com/apourman/qbs/commit/087356a0ecaa3d5a3e3494dc85f21f081d300a88))
* **backlog:** open the board in qbs app ([#304](https://github.com/apourman/qbs/issues/304)) ([e67a056](https://github.com/apourman/qbs/commit/e67a05610a4963f8456156406ac69e1bde6d81fd))
* license qbs under MIT and ship third-party notices ([#299](https://github.com/apourman/qbs/issues/299)) ([e823a0a](https://github.com/apourman/qbs/commit/e823a0a8a63360af33bc152b9b283bfca54967c7))
* **usage:** show the tokens each project used, with qbs usage ([#318](https://github.com/apourman/qbs/issues/318)) ([4681c74](https://github.com/apourman/qbs/commit/4681c7420420da34b2b31fca45146f0ed0feb059))


### Bug Fixes

* **app:** count files that are too large towards what a project may use ([#336](https://github.com/apourman/qbs/issues/336)) ([d9a2c94](https://github.com/apourman/qbs/commit/d9a2c9400beba9f896f67222b47f099f59b237d5))
* **app:** count the Git name and email set for the code folder ([#306](https://github.com/apourman/qbs/issues/306)) ([1c0dc42](https://github.com/apourman/qbs/commit/1c0dc42bd6d92b995a8cfc688b2f4d49bc8e26cf))
* **app:** keep the board to a project's own files, and limit what is read ([#326](https://github.com/apourman/qbs/issues/326)) ([6dbb80c](https://github.com/apourman/qbs/commit/6dbb80c8cf840df9677eeaefb0d48f80a512e915))
* **app:** let a new project use the old name of a renamed Forgejo repository ([#303](https://github.com/apourman/qbs/issues/303)) ([f9f0140](https://github.com/apourman/qbs/commit/f9f01402e3740c5f5a15751568df70c5c0393581))
* **app:** let the Windows browser in under WSL's mirrored networking ([#309](https://github.com/apourman/qbs/issues/309)) ([8575566](https://github.com/apourman/qbs/commit/857556604260c007d91d347876bba5a075fc7da1))
* **app:** open the qbs that already runs for a folder ([#300](https://github.com/apourman/qbs/issues/300)) ([6293221](https://github.com/apourman/qbs/commit/6293221354640138b6521a9a7f5dfb1bc1eb3790))
* **app:** see a failing or stopped backup of older notes ([#324](https://github.com/apourman/qbs/issues/324)) ([38af649](https://github.com/apourman/qbs/commit/38af64954a3bc0b2ab98c6c8b179106dd047cdd3))
* **app:** wait for ::1 too before taking a stopped app's port ([#329](https://github.com/apourman/qbs/issues/329)) ([f05a73e](https://github.com/apourman/qbs/commit/f05a73eb6ab1a6aa13b3573c730979897f9992f0))
* **backlog-dispatch:** keep lists and board decisions out of item sessions' reach ([#338](https://github.com/apourman/qbs/issues/338)) ([8ae843c](https://github.com/apourman/qbs/commit/8ae843c6bc2a70a7d6f52f60be7fa31c5ee9ef1f))
* **backlog-dispatch:** keep the lists as written when folders are linked ([#344](https://github.com/apourman/qbs/issues/344)) ([42de6f1](https://github.com/apourman/qbs/commit/42de6f10ecc1c0686b46e705a2e262c01e1a61cb))
* **backlog-dispatch:** mark the user's answers and refill slots in unattended runs ([#305](https://github.com/apourman/qbs/issues/305)) ([5a871a0](https://github.com/apourman/qbs/commit/5a871a0ebb1e1225de58efe79f408de3c5462fc2))
* **backlog:** add an item also beside one with an enormous number ([#343](https://github.com/apourman/qbs/issues/343)) ([dc2c142](https://github.com/apourman/qbs/commit/dc2c142800667869a35ef204080f776815aff5eb))
* **backlog:** keep an item's text when its header has a body line ([#335](https://github.com/apourman/qbs/issues/335)) ([a082ce6](https://github.com/apourman/qbs/commit/a082ce63ee387076914a0913fad1245dba514f75))
* **backlog:** read items with CRLF line endings or a byte order mark ([#340](https://github.com/apourman/qbs/issues/340)) ([14463f3](https://github.com/apourman/qbs/commit/14463f308a37fa05e1573ace49b8825a7ea8f666))
* **clean:** compare ignored copies in chunks ([#291](https://github.com/apourman/qbs/issues/291)) ([9ed8e6a](https://github.com/apourman/qbs/commit/9ed8e6a4fd6f9c6bd1e603e262d87027ea1b3cab))
* **init:** add no entries for a docs worktree to the shared excludes ([#347](https://github.com/apourman/qbs/issues/347)) ([c259dac](https://github.com/apourman/qbs/commit/c259dacea1c17ec806351c618ce6fb8fc7a397f4))
* **init:** hide the guides when docs is in a submodule ([#345](https://github.com/apourman/qbs/issues/345)) ([a39c5dc](https://github.com/apourman/qbs/commit/a39c5dc939f2a5f0c2651661e6b2bced783f8e6b))
* **init:** hide the guides where docs leads, and take Windows junctions as context folders ([#341](https://github.com/apourman/qbs/issues/341)) ([f52c5f7](https://github.com/apourman/qbs/commit/f52c5f7fe31943ddb5f8c83757d2e8498e062e96))
* **init:** stop when a docs link opens another folder than the one checked ([#346](https://github.com/apourman/qbs/issues/346)) ([7cfb860](https://github.com/apourman/qbs/commit/7cfb8608b2a590aeba0430b79dceaac066553757))
* **init:** stop when docs leads out of the repository ([#337](https://github.com/apourman/qbs/issues/337)) ([90abfbe](https://github.com/apourman/qbs/commit/90abfbea770d1f8972d4ec5c7dae52982c365275))
* print names from files without control characters ([#339](https://github.com/apourman/qbs/issues/339)) ([7235156](https://github.com/apourman/qbs/commit/7235156d2e0cf065f3d3f6054f94d3d4bc7939f8))
* **project-structure:** allow each example package's README and lockfile ([#301](https://github.com/apourman/qbs/issues/301)) ([b1cf778](https://github.com/apourman/qbs/commit/b1cf7783f7d7d35efb242aa68cf2891d0a29a1f9))
* **project-structure:** keep the Rust example's server running when one request fails ([#295](https://github.com/apourman/qbs/issues/295)) ([851c798](https://github.com/apourman/qbs/commit/851c798ce4e544cb38cca4d02493de22f0393182))
* **project-structure:** put the Rust example's server behind a proxy that limits requests ([#314](https://github.com/apourman/qbs/issues/314)) ([6aad3ad](https://github.com/apourman/qbs/commit/6aad3adc8b4f4620e5eff59d1619810c437db4c1))
* read Markdown files saved with a byte order mark or CRLF ([#342](https://github.com/apourman/qbs/issues/342)) ([87c662f](https://github.com/apourman/qbs/commit/87c662f8312ad80e30aa3a4f9b0461d929d7e86f))
* run Git on the folder it is meant for when qbs starts inside a hook or alias ([#321](https://github.com/apourman/qbs/issues/321)) ([e3c37ae](https://github.com/apourman/qbs/commit/e3c37aed72953a9bd20fa1b9feaa796f1ce09809))
* **ship-staged:** accept only https, or http for localhost, in forgejo-api.sh ([#307](https://github.com/apourman/qbs/issues/307)) ([1f08400](https://github.com/apourman/qbs/commit/1f08400378c01531266440e032c3617a37a370f2))
* **ship-staged:** compare whole IPv6 hosts in forgejo-api.sh's origin check ([#316](https://github.com/apourman/qbs/issues/316)) ([319652b](https://github.com/apourman/qbs/commit/319652bbf732e870898fd775e49e6cd302b1bc3b))
* **ship-staged:** delete only the remote branch when merging into staging ([#290](https://github.com/apourman/qbs/issues/290)) ([07d6471](https://github.com/apourman/qbs/commit/07d6471beb54cb8381640f382da1d6feaf5ad671))
* **ship-staged:** keep git's push and pull to a localhost remote on 127.0.0.1 ([#313](https://github.com/apourman/qbs/issues/313)) ([2f078e5](https://github.com/apourman/qbs/commit/2f078e515497ffe5cb3535a4b278529034637cd4))
* **ship-staged:** keep submodule and Git LFS requests to a localhost remote on 127.0.0.1 ([#322](https://github.com/apourman/qbs/issues/322)) ([339eb7b](https://github.com/apourman/qbs/commit/339eb7b555f38cc9780317d70396dfa34ab3f86f))
* **ship-staged:** reach a localhost Forgejo at 127.0.0.1 ([#297](https://github.com/apourman/qbs/issues/297)) ([9da3eff](https://github.com/apourman/qbs/commit/9da3effcb37250058293481d72bc3c3611890040))
* **ship-staged:** remove the temporary staging worktree and tighten the branch delete ([#296](https://github.com/apourman/qbs/issues/296)) ([c01c77f](https://github.com/apourman/qbs/commit/c01c77fa25c8d17ba0ed04b86a9668d96c49b3d9))
* **skills:** take Enter as no at the replace-skill prompt ([#317](https://github.com/apourman/qbs/issues/317)) ([3181768](https://github.com/apourman/qbs/commit/31817685a799cb86a69752d3056dcd6454774bb4))
* **test:** keep test runs off the usual port of qbs app ([#334](https://github.com/apourman/qbs/issues/334)) ([ee0dec3](https://github.com/apourman/qbs/commit/ee0dec396c6cc547fb518293e7fe757b818add65))
* **to-tickets:** take requirements only from the maintainer ([#294](https://github.com/apourman/qbs/issues/294)) ([0514f52](https://github.com/apourman/qbs/commit/0514f52fdc8a23424875b9aeba193e2bef8410a8))


### Documentation

* **app:** say why the Windows browser is refused under WSL's consomme networking ([#315](https://github.com/apourman/qbs/issues/315)) ([efc981e](https://github.com/apourman/qbs/commit/efc981e1616cbea42777c7764dd3f8c750751072))

## [0.72.0](https://github.com/apourman/qbs/compare/v0.71.0...v0.72.0) (2026-12-28)


### Features

* **app:** add a Setup page that shows what qbs can use and where things go ([#277](https://github.com/apourman/qbs/issues/277)) ([d768182](https://github.com/apourman/qbs/commit/d768182056d7a97529b33b330e829017c679ed27))
* **app:** connect and disconnect Forgejo on the Setup page ([#279](https://github.com/apourman/qbs/issues/279)) ([5e4c35c](https://github.com/apourman/qbs/commit/5e4c35c52d81d9eb20fbfe1e8b193cb0251a68f9))
* **app:** connect and disconnect GitHub on the Setup page ([#282](https://github.com/apourman/qbs/issues/282)) ([af92231](https://github.com/apourman/qbs/commit/af92231821f67f32a9644a5f730c4ffd8989d8a5))
* **app:** let in only the browser that qbs opened ([#276](https://github.com/apourman/qbs/issues/276)) ([44f68af](https://github.com/apourman/qbs/commit/44f68afc5f622e780b5f18d49d0b5fffe5dd2ce7))
* **app:** open qbs in its own window from the Start menu or a Linux desktop ([#274](https://github.com/apourman/qbs/issues/274)) ([9eafdd5](https://github.com/apourman/qbs/commit/9eafdd56937ab3825b4acdc384ad29eebf8def1e))
* **app:** put new projects straight on GitHub, and ask one question about where code lives ([#285](https://github.com/apourman/qbs/issues/285)) ([e6718bf](https://github.com/apourman/qbs/commit/e6718bf2d881513569093a9865146372975b3a8c))
* **app:** see every project on one page and create new ones with qbs app ([#273](https://github.com/apourman/qbs/issues/273)) ([0b4263a](https://github.com/apourman/qbs/commit/0b4263aefec4a306c51f8834034a0ed84a12f869))


### Bug Fixes

* **app:** keep to the user's own programs and the project's own files ([#286](https://github.com/apourman/qbs/issues/286)) ([601f5b2](https://github.com/apourman/qbs/commit/601f5b2e59a1a169e8bc0b2363d1e14b77674f81))
* **app:** know a folder around the project by any of its names ([#287](https://github.com/apourman/qbs/issues/287)) ([8ca701e](https://github.com/apourman/qbs/commit/8ca701e05d2f8c56d5297cb1b852b82757bc7b08))

## [0.71.0](https://github.com/apourman/qbs/compare/v0.70.0...v0.71.0) (2026-12-28)


### Features

* **skills:** write the 3D skills for any camera and art style ([#283](https://github.com/apourman/qbs/issues/283)) ([2362eae](https://github.com/apourman/qbs/commit/2362eae562ad9243392de8a23be61291eaa8b043))

## [0.70.0](https://github.com/apourman/qbs/compare/v0.69.0...v0.70.0) (2026-12-28)


### Features

* **skills:** add board-meeting and an optional road map file per project ([#280](https://github.com/apourman/qbs/issues/280)) ([1f3f4c4](https://github.com/apourman/qbs/commit/1f3f4c4a54c80e4d76e00c08e86481cfb9230cae))

## [0.69.0](https://github.com/apourman/qbs/compare/v0.68.0...v0.69.0) (2026-12-27)


### Features

* **backlog-dispatch:** report what old sessions left when a list finishes, and ask before removing it ([#267](https://github.com/apourman/qbs/issues/267)) ([1a33481](https://github.com/apourman/qbs/commit/1a33481663a3103834ac16b2c53feddc20587554))
* **clean:** add qbs clean to list and remove what old sessions left in worktrees ([#266](https://github.com/apourman/qbs/issues/266)) ([66b10cd](https://github.com/apourman/qbs/commit/66b10cdf32d308904fbd7251b571df1801fbbbd0))
* **clean:** list and remove old session temp folders ([#268](https://github.com/apourman/qbs/issues/268)) ([1a96743](https://github.com/apourman/qbs/commit/1a96743f1781cbadef80eec861f6ffdf2c24eff5))


### Bug Fixes

* **clean:** read only small ordinary files as Git pointers ([#269](https://github.com/apourman/qbs/issues/269)) ([c98d52b](https://github.com/apourman/qbs/commit/c98d52b961914421b36582e251c7d5c96b879100))
* **ship-staged:** remove what a session made when it ships or hands an item back ([#265](https://github.com/apourman/qbs/issues/265)) ([7419d14](https://github.com/apourman/qbs/commit/7419d1418ffc52417f65ff241558727e0cf39d0e))

## [0.68.0](https://github.com/apourman/qbs/compare/v0.67.0...v0.68.0) (2026-12-26)


### Features

* **backlog-dispatch:** title the top session after its lists and the items being worked ([#262](https://github.com/apourman/qbs/issues/262)) ([422091c](https://github.com/apourman/qbs/commit/422091c13f3b3b5df7d8cb7d7a097275144e9077))

## [0.67.0](https://github.com/apourman/qbs/compare/v0.66.0...v0.67.0) (2026-12-26)


### Features

* **project-structure:** keep tests in their own directory, not beside the code ([#259](https://github.com/apourman/qbs/issues/259)) ([7b5e25a](https://github.com/apourman/qbs/commit/7b5e25afed4d32bdf30105d787df79cc745535de))

## [0.66.0](https://github.com/apourman/qbs/compare/v0.65.1...v0.66.0) (2026-12-25)


### Features

* **backlog-dispatch:** run lists in two layers, without a dispatch session per list ([#257](https://github.com/apourman/qbs/issues/257)) ([a02865e](https://github.com/apourman/qbs/commit/a02865e67eff23458d34665626063b82b7e1e38f))

## [0.65.1](https://github.com/apourman/qbs/compare/v0.65.0...v0.65.1) (2026-12-24)


### Bug Fixes

* **skills:** make 3d-asset-pipeline match the approved picture up close ([#254](https://github.com/apourman/qbs/issues/254)) ([4760228](https://github.com/apourman/qbs/commit/476022867237c2a30425b24f6c9bdae3d7f9d2ca))

## [0.65.0](https://github.com/apourman/qbs/compare/v0.64.0...v0.65.0) (2026-12-24)


### Features

* **skills:** add concept-artist and 3d-asset-pipeline, a shared standard for 3D assets ([#251](https://github.com/apourman/qbs/issues/251)) ([a229a2a](https://github.com/apourman/qbs/commit/a229a2a7920e20ea2f894b494642b1ad4f57be40))

## [0.64.0](https://github.com/apourman/qbs/compare/v0.63.0...v0.64.0) (2026-12-24)


### Features

* **backlog-dispatch:** run every list from one top session ([#248](https://github.com/apourman/qbs/issues/248)) ([448d865](https://github.com/apourman/qbs/commit/448d8652d5a81c1d62d7ddb2476e01d9bdc1ec12))

## [0.63.0](https://github.com/apourman/qbs/compare/v0.62.0...v0.63.0) (2026-12-24)


### Features

* **project-structure:** report effects on other features as domain events, and say who may react ([#246](https://github.com/apourman/qbs/issues/246)) ([4c3427f](https://github.com/apourman/qbs/commit/4c3427fcf15aae65e34b75f3699972b91feff22e))

## [0.62.0](https://github.com/apourman/qbs/compare/v0.61.0...v0.62.0) (2026-12-22)


### Features

* **backlog-dispatch:** named lists, one file each, with a shared session limit ([#238](https://github.com/apourman/qbs/issues/238)) ([5b104c7](https://github.com/apourman/qbs/commit/5b104c740cbb82a819b5318363dbc5ee60a91b24))
* **skills:** stop shipping 23 unused or replaced skills ([#243](https://github.com/apourman/qbs/issues/243)) ([64b30f2](https://github.com/apourman/qbs/commit/64b30f2fb22f23e003fb4a41a00f74bbf306bb0f))

## [0.61.0](https://github.com/apourman/qbs/compare/v0.60.0...v0.61.0) (2026-12-22)


### Features

* **project-structure:** add the Godot (GDScript) worked example ([#239](https://github.com/apourman/qbs/issues/239)) ([b7a5c0f](https://github.com/apourman/qbs/commit/b7a5c0f2e5e82b69220ba1a43d06c5f7e4cd6b79))

## [0.60.0](https://github.com/apourman/qbs/compare/v0.59.0...v0.60.0) (2026-12-22)


### ⚠ BREAKING CHANGES

* **project-structure:** guards built from the project-structure examples now reject a domain, use case or data file that imports another feature, and the conventions checks require an interface beside every use case.

### Features

* **project-structure:** features never reach each other, and every use case has an interface ([#240](https://github.com/apourman/qbs/issues/240)) ([6dcf41f](https://github.com/apourman/qbs/commit/6dcf41f45aefa818ac258a3a95bdf4a9bfb42b0d))

## [0.59.0](https://github.com/apourman/qbs/compare/v0.58.0...v0.59.0) (2026-12-22)


### Features

* **update-readmes:** add check-readmes.sh as the skill's done condition ([#235](https://github.com/apourman/qbs/issues/235)) ([c282ba0](https://github.com/apourman/qbs/commit/c282ba0828101dc12e427a524713aee7e54fe72b))


### Bug Fixes

* **update-readmes:** audit the whole README and move misplaced content out before updating facts ([#233](https://github.com/apourman/qbs/issues/233)) ([5d06b7e](https://github.com/apourman/qbs/commit/5d06b7e933a43bfd595c0c203009d2d1da3bf475))
* **update-readmes:** sort a deleted child README's content instead of pasting it into the parent ([#234](https://github.com/apourman/qbs/issues/234)) ([6ed2bcf](https://github.com/apourman/qbs/commit/6ed2bcf748e0e153af77586e60c52acd0af2bf1b))


### Documentation

* **update-readmes:** link files named in a README table ([#232](https://github.com/apourman/qbs/issues/232)) ([47ef1b0](https://github.com/apourman/qbs/commit/47ef1b044177292d04dd42241b0c59402b1e78d8))

## [0.58.0](https://github.com/apourman/qbs/compare/v0.57.0...v0.58.0) (2026-12-21)


### Features

* **project-structure:** name every use-case class with a UseCase suffix ([#227](https://github.com/apourman/qbs/issues/227)) ([636d85c](https://github.com/apourman/qbs/commit/636d85cde79ade9f06c6754f1f3bbd6315daec80))


### Bug Fixes

* **project-structure:** refuse a Rust example total whose cents overflow ([#229](https://github.com/apourman/qbs/issues/229)) ([87a0c77](https://github.com/apourman/qbs/commit/87a0c77cad12e327fede09b29587d0a1861fe967))


### Documentation

* **project-structure:** finish the UseCase suffix rule from its review ([#228](https://github.com/apourman/qbs/issues/228)) ([3b3d4be](https://github.com/apourman/qbs/commit/3b3d4be9f3965cede9996eefa9c6e072c427df4b))

## [0.57.0](https://github.com/apourman/qbs/compare/v0.56.0...v0.57.0) (2026-12-21)


### Features

* **project-structure:** give the worked example in every main language, with an index ([#224](https://github.com/apourman/qbs/issues/224)) ([e4573e5](https://github.com/apourman/qbs/commit/e4573e5f813f485bc7403f9ec8f1f14593b872dd))
* **project-structure:** make each use case one named class with execute ([#223](https://github.com/apourman/qbs/issues/223)) ([164d003](https://github.com/apourman/qbs/commit/164d0030a64a345311b76573d04d005dd785ebd3))
* **project-structure:** require every layer to be a directory ([#221](https://github.com/apourman/qbs/issues/221)) ([5d7c7fe](https://github.com/apourman/qbs/commit/5d7c7fecc25d10310b8a03516470eb6ed762d258))
* **project-structure:** tell Rust projects a layer's module file is &lt;layer&gt;/mod.rs ([#222](https://github.com/apourman/qbs/issues/222)) ([c0416fa](https://github.com/apourman/qbs/commit/c0416fafa443313159fd0f29ca8ccf89102b9763))

## [0.56.0](https://github.com/apourman/qbs/compare/v0.55.0...v0.56.0) (2026-12-20)


### Features

* run every suite once at promotion, so a branch's gate may run only what it reaches ([#218](https://github.com/apourman/qbs/issues/218)) ([9602d25](https://github.com/apourman/qbs/commit/9602d25dc4229cfebf137390dcd56b478170a4f5))

## [0.55.0](https://github.com/apourman/qbs/compare/v0.54.0...v0.55.0) (2026-12-20)


### Features

* give each run its own copy instead of taking turns ([#215](https://github.com/apourman/qbs/issues/215)) ([3663997](https://github.com/apourman/qbs/commit/3663997447eed59cd8363284a028c12072f5cc42))

## [0.54.0](https://github.com/apourman/qbs/compare/v0.53.0...v0.54.0) (2026-12-20)


### Features

* add backlog-dispatch to run a list of backlog items, one session each ([#208](https://github.com/apourman/qbs/issues/208)) ([755a99c](https://github.com/apourman/qbs/commit/755a99c022a50e4d2a3f515397072182f9295f3c))
* let backlog-session resume a half-done item ([#207](https://github.com/apourman/qbs/issues/207)) ([73a0518](https://github.com/apourman/qbs/commit/73a05183488deb2df409b9f2bd9e035b357b5b31))


### Bug Fixes

* let backlog-dispatch's main session mark launched items done ([#212](https://github.com/apourman/qbs/issues/212)) ([86ab986](https://github.com/apourman/qbs/commit/86ab986546aa4351a46785dbf6ea791890579728))
* restore the view when Back lands on a hand-typed #fragment ([#211](https://github.com/apourman/qbs/issues/211)) ([7bdf5aa](https://github.com/apourman/qbs/commit/7bdf5aa170ca467bd2f77f2c0ebd4bb4365e6dc6))
* update setup-ts-deep-modules for the feature-first layout ([#210](https://github.com/apourman/qbs/issues/210)) ([782acb3](https://github.com/apourman/qbs/commit/782acb38c527c4b9d070c9bc6e3b961835567b39))


### Documentation

* name backlog-dispatch's files in the backlog template ([#209](https://github.com/apourman/qbs/issues/209)) ([0b9c3f9](https://github.com/apourman/qbs/commit/0b9c3f90e50c0211c86aa732c71a306df3f48cbf))

## [0.53.0](https://github.com/apourman/qbs/compare/v0.52.2...v0.53.0) (2026-12-18)


### Features

* give project-structure a worked example of a feature and its guard ([#203](https://github.com/apourman/qbs/issues/203)) ([a7327bc](https://github.com/apourman/qbs/commit/a7327bc7ef408e41f5ed8d5fffbea9844c22fb93))


### Bug Fixes

* run the example's layer guard on the whole package directory ([#204](https://github.com/apourman/qbs/issues/204)) ([15b5dfb](https://github.com/apourman/qbs/commit/15b5dfb6cc2b9e29607d15ce8e647c2e06061586))

## [0.52.2](https://github.com/apourman/qbs/compare/v0.52.1...v0.52.2) (2026-12-18)


### Bug Fixes

* let architecture reviews keep the structure's seams, and name re-checks in project-structure ([#199](https://github.com/apourman/qbs/issues/199)) ([fef05c7](https://github.com/apourman/qbs/commit/fef05c7e67905051e988e02b3219a6adbd245082))
* make the layer rule and ponytail agree, and keep repository interfaces in domain ([#197](https://github.com/apourman/qbs/issues/197)) ([8695a29](https://github.com/apourman/qbs/commit/8695a2986b08bcce7d8cb19312f6398ac4354c04))
* qualify codebase-design's seam rules where they are stated ([#200](https://github.com/apourman/qbs/issues/200)) ([73baf1f](https://github.com/apourman/qbs/commit/73baf1f3ab2fb32e3eea23e0ed3fcda9a3f8944b))


### Documentation

* record repository interfaces in the ADR map, not as a deviation ([#198](https://github.com/apourman/qbs/issues/198)) ([625843f](https://github.com/apourman/qbs/commit/625843ffc64712734f8ee4ae8de7e8c4202bfa59))

## [0.52.1](https://github.com/apourman/qbs/compare/v0.52.0...v0.52.1) (2026-12-15)


### Bug Fixes

* check non-ASCII paths in the root check ([#192](https://github.com/apourman/qbs/issues/192)) ([b41a7db](https://github.com/apourman/qbs/commit/b41a7dbd95c6cb389ab0c4d3efdd67caa67a7fd5))
* refresh unchanged builtin skills imported before the marker ([#194](https://github.com/apourman/qbs/issues/194)) ([0b37542](https://github.com/apourman/qbs/commit/0b375427b092a1b1d93c981192039be1968fb705))
* refuse flag-like titles in qbs backlog new ([#193](https://github.com/apourman/qbs/issues/193)) ([c1b6948](https://github.com/apourman/qbs/commit/c1b6948472ee5ac23f0a763ac1020eae50b2c66f))

## [0.52.0](https://github.com/apourman/qbs/compare/v0.51.1...v0.52.0) (2026-12-15)


### Features

* check inherited packages, feature roots and build files in the root check ([#188](https://github.com/apourman/qbs/issues/188)) ([fc09bcb](https://github.com/apourman/qbs/commit/fc09bcb241dba05c772816139b4026ae33926918))
* check project structure inside packages in backlog sessions and review ([#186](https://github.com/apourman/qbs/issues/186)) ([97accfd](https://github.com/apourman/qbs/commit/97accfdc31b525cf208b31f639a3d7b5e4d5957e))
* fail the root check on files outside a feature's layer ([#187](https://github.com/apourman/qbs/issues/187)) ([a6e0109](https://github.com/apourman/qbs/commit/a6e01096d64c9f1723c0228b97017e046afc793a))
* teach project-structure and the shared rules the structure block ([#189](https://github.com/apourman/qbs/issues/189)) ([faaa86d](https://github.com/apourman/qbs/commit/faaa86d0745f7b1f2cd93f7b5c76836ed630faeb))

## [0.51.1](https://github.com/apourman/qbs/compare/v0.51.0...v0.51.1) (2026-12-15)


### Bug Fixes

* stop tracking .specs and guard shared context ([#183](https://github.com/apourman/qbs/issues/183)) ([f42ad39](https://github.com/apourman/qbs/commit/f42ad39f331e372d5c2a41a1b1dac3f4799d68af))

## [0.51.0](https://github.com/apourman/qbs/compare/v0.50.1...v0.51.0) (2026-12-15)


### Features

* add a new-project skill that starts qbs projects on Forgejo ([#180](https://github.com/apourman/qbs/issues/180)) ([a4a4ef6](https://github.com/apourman/qbs/commit/a4a4ef6782e77d3cbae9062f11771dd94886dc25))

## [0.50.1](https://github.com/apourman/qbs/compare/v0.50.0...v0.50.1) (2026-12-14)


### Bug Fixes

* **project-structure:** catch packages nested in reserved directories during adopt ([#177](https://github.com/apourman/qbs/issues/177)) ([eda2c41](https://github.com/apourman/qbs/commit/eda2c41644224f8df7e89df17f004a5221829858))

## [0.50.0](https://github.com/apourman/qbs/compare/v0.49.0...v0.50.0) (2026-12-13)


### Features

* make the project structure feature-first inside every package ([#165](https://github.com/apourman/qbs/issues/165)) ([fc803be](https://github.com/apourman/qbs/commit/fc803be9f3e04375459d6a2df7cf34f2be15d719))


### Bug Fixes

* allow one file per layer and let features use shared/ layer to layer ([#166](https://github.com/apourman/qbs/issues/166)) ([2d4ddfe](https://github.com/apourman/qbs/commit/2d4ddfe88e965cb82ff03ebd2afa0f719ca46f35))
* say shared/ never uses a feature ([#167](https://github.com/apourman/qbs/issues/167)) ([4da1c12](https://github.com/apourman/qbs/commit/4da1c124ceaa0689d2df6a6a65e2a44f5808f9ce))


### Documentation

* count the final review's own fixes as reviewed ([#164](https://github.com/apourman/qbs/issues/164)) ([23d7c6b](https://github.com/apourman/qbs/commit/23d7c6b5ee4f1d93730969635844b5a410600bbb))

## [0.49.0](https://github.com/apourman/qbs/compare/v0.48.1...v0.49.0) (2026-12-13)


### Features

* batch unjudged features into one staging live test at Promote ([#161](https://github.com/apourman/qbs/issues/161)) ([e99c919](https://github.com/apourman/qbs/commit/e99c919a95a47388cc9a96ceee57caf1fa4c3d40))
* check backlog items automatically before they ship ([#155](https://github.com/apourman/qbs/issues/155)) ([1ee0e91](https://github.com/apourman/qbs/commit/1ee0e914a1d85e03852771cf3437b7cfa0220ba9))
* end a backlog session cleanly when an item turns out too big ([#159](https://github.com/apourman/qbs/issues/159)) ([ea9bdc2](https://github.com/apourman/qbs/commit/ea9bdc29fc99632ddbe992c12884d8de90db1e75))
* fix final-review findings by rule instead of asking ([#157](https://github.com/apourman/qbs/issues/157)) ([7098ab9](https://github.com/apourman/qbs/commit/7098ab903ef5eb748274b88b27898b3d76aa6613))
* run all of Ship in one subagent ([#160](https://github.com/apourman/qbs/issues/160)) ([f39a0ba](https://github.com/apourman/qbs/commit/f39a0ba1e2907af516a144855de1bd3361b06262))
* run the live test only when asked ([#158](https://github.com/apourman/qbs/issues/158)) ([6086321](https://github.com/apourman/qbs/commit/60863216179f6e56c085668dc10dcbb071cbfd02))
* ship into staging without stopping for approvals ([#156](https://github.com/apourman/qbs/issues/156)) ([a84f516](https://github.com/apourman/qbs/commit/a84f51629a67900faf4adad2e8619bf925472103))

## [0.48.1](https://github.com/apourman/qbs/compare/v0.48.0...v0.48.1) (2026-12-12)


### Bug Fixes

* make the opt-in local auto-update install on master ([#152](https://github.com/apourman/qbs/issues/152)) ([675f7c9](https://github.com/apourman/qbs/commit/675f7c90ae976907967c02f93b2bee272dfde17b))

## [0.48.0](https://github.com/apourman/qbs/compare/v0.47.1...v0.48.0) (2026-12-12)


### Features

* add a reddit-research skill that saves top Reddit comments as research ([#139](https://github.com/apourman/qbs/issues/139)) ([85bfb90](https://github.com/apourman/qbs/commit/85bfb90e3e3d6e30567cfff72fa50e01e4da1d41))


### Documentation

* let tests cross layers in the project-structure ADR ([#148](https://github.com/apourman/qbs/issues/148)) ([ebc4c23](https://github.com/apourman/qbs/commit/ebc4c23daa1c52fd5d1ebb3297c054724b40f04b))

## [0.47.1](https://github.com/apourman/qbs/compare/v0.47.0...v0.47.1) (2026-12-09)


### Bug Fixes

* make update-docs always run update-readmes and report it ([#137](https://github.com/apourman/qbs/issues/137)) ([1ad0936](https://github.com/apourman/qbs/commit/1ad093601ccd09b2342305e5cd0f3371c9527c1f))

## [0.47.0](https://github.com/apourman/qbs/compare/v0.46.0...v0.47.0) (2026-12-09)


### Features

* draw a topology diagram in module READMEs ([#135](https://github.com/apourman/qbs/issues/135)) ([c2df755](https://github.com/apourman/qbs/commit/c2df75522718c5fee147529b2ba4f07218a1cba9))

## [0.46.0](https://github.com/apourman/qbs/compare/v0.45.0...v0.46.0) (2026-12-08)


### Features

* ship through Forgejo and mirror to GitHub ([#133](https://github.com/apourman/qbs/issues/133)) ([3cc8fbc](https://github.com/apourman/qbs/commit/3cc8fbc0ea38cb2eaec4751482467ba6fafb467b))

## [0.45.0](https://github.com/apourman/qbs/compare/v0.44.0...v0.45.0) (2026-12-07)


### Features

* enforce the project structure in backlog sessions and tests ([#131](https://github.com/apourman/qbs/issues/131)) ([e022029](https://github.com/apourman/qbs/commit/e0220290a9659a15a62692d97b3e59ec7153b976))

## [0.44.0](https://github.com/apourman/qbs/compare/v0.43.0...v0.44.0) (2026-12-07)


### Features

* add a project-structure rule and skill ([#129](https://github.com/apourman/qbs/issues/129)) ([718066b](https://github.com/apourman/qbs/commit/718066b3a185c6740e367cfca8e11b9ec09aecea))

## [0.43.0](https://github.com/apourman/qbs/compare/v0.42.0...v0.43.0) (2026-12-05)


### Features

* tag backlog items and show tags in the portal ([#126](https://github.com/apourman/qbs/issues/126)) ([dd6c5d5](https://github.com/apourman/qbs/commit/dd6c5d5483099cb1c73db149124b7d129176a7b9))

## [0.42.0](https://github.com/apourman/qbs/compare/v0.41.0...v0.42.0) (2026-11-29)


### Features

* review before the live-test hand-off in ship-staged ([#124](https://github.com/apourman/qbs/issues/124)) ([ede4783](https://github.com/apourman/qbs/commit/ede4783d6c71581017bbd5e55efb0f958cee5e5b))

## [0.41.0](https://github.com/apourman/qbs/compare/v0.40.0...v0.41.0) (2026-11-27)


### Features

* add update-readmes skill and keep docs lean ([#121](https://github.com/apourman/qbs/issues/121)) ([74e76ab](https://github.com/apourman/qbs/commit/74e76abfdcefe67164446ecf3ad0ad4399582d88))

## [0.40.0](https://github.com/apourman/qbs/compare/v0.39.1...v0.40.0) (2026-11-27)


### Features

* delegate ship-staged's routine stretches to cheap subagents ([#119](https://github.com/apourman/qbs/issues/119)) ([078184a](https://github.com/apourman/qbs/commit/078184abe18ed2a1686a7bbd34e2f0ebdb509aa4))

## [0.39.1](https://github.com/apourman/qbs/compare/v0.39.0...v0.39.1) (2026-11-25)


### Bug Fixes

* read only what backlog-session's pick needs ([#117](https://github.com/apourman/qbs/issues/117)) ([4434f9d](https://github.com/apourman/qbs/commit/4434f9d503f8c4be8312597fe00d9b5384b5fad7))

## [0.39.0](https://github.com/apourman/qbs/compare/v0.38.1...v0.39.0) (2026-11-21)


### Features

* show the project name in the backlog portal header ([#112](https://github.com/apourman/qbs/issues/112)) ([ab5b20f](https://github.com/apourman/qbs/commit/ab5b20f9d2fc6033e460eb9ec0d9515473c7e8e0))


### Bug Fixes

* close the 2026-11-21 security audit findings ([#114](https://github.com/apourman/qbs/issues/114)) ([242806c](https://github.com/apourman/qbs/commit/242806c2ff3524c4513b9d60fe5524867bca702f))
* squash Ship pull requests with their own title and body ([#113](https://github.com/apourman/qbs/issues/113)) ([92979f4](https://github.com/apourman/qbs/commit/92979f4603064d90de22819c0f24d311f3c15b42))

## [0.38.1](https://github.com/apourman/qbs/compare/v0.38.0...v0.38.1) (2026-11-11)


### Bug Fixes

* resync staging by fast-forward or rebase, never merge ([#110](https://github.com/apourman/qbs/issues/110)) ([b34c3e5](https://github.com/apourman/qbs/commit/b34c3e5f531efd6dc8d80ccc441db51e7e5dd23e))

## [0.38.0](https://github.com/apourman/qbs/compare/v0.37.0...v0.38.0) (2026-11-10)


### Features

* add URL routes to the backlog portal ([#108](https://github.com/apourman/qbs/issues/108)) ([2840f47](https://github.com/apourman/qbs/commit/2840f47899ab7f0c370c7f0dbdd54b330d9da03b))

## [0.37.0](https://github.com/apourman/qbs/compare/v0.36.0...v0.37.0) (2026-11-10)


### Features

* add security review to ship-staged and a standalone security audit ([#106](https://github.com/apourman/qbs/issues/106)) ([b67176d](https://github.com/apourman/qbs/commit/b67176dd608d0f1523b5f5820e70a5d3f840a16a))

## [0.36.0](https://github.com/apourman/qbs/compare/v0.35.0...v0.36.0) (2026-11-04)


### Features

* have ship-staged explain work in plain language ([#104](https://github.com/apourman/qbs/issues/104)) ([c93bbb2](https://github.com/apourman/qbs/commit/c93bbb2bcc94dc74e7e9c380ff1fd62b3f96eb1c))

## [0.35.0](https://github.com/apourman/qbs/compare/v0.34.0...v0.35.0) (2026-11-04)


### Features

* have agents offer to do user-required steps themselves ([#102](https://github.com/apourman/qbs/issues/102)) ([43fea83](https://github.com/apourman/qbs/commit/43fea83e167e4d7fbeaa9ec5ee0360548d7fdb67))

## [0.34.0](https://github.com/apourman/qbs/compare/v0.33.0...v0.34.0) (2026-10-30)


### Features

* track a spec's tickets as backlog items in its area ([#100](https://github.com/apourman/qbs/issues/100)) ([936d7ba](https://github.com/apourman/qbs/commit/936d7ba3f5b6a21e109e27c27ee4ccb5b4b9cd7e))

## [0.33.0](https://github.com/apourman/qbs/compare/v0.32.0...v0.33.0) (2026-10-27)


### Features

* add backlog-add skill with images on the backlog board ([#98](https://github.com/apourman/qbs/issues/98)) ([de14868](https://github.com/apourman/qbs/commit/de14868d82258d8e8da3e158ef4eb61b8cfda6ca))

## [0.32.0](https://github.com/apourman/qbs/compare/v0.31.0...v0.32.0) (2026-10-27)


### Features

* keep the working branch current with origin in ship-staged ([#95](https://github.com/apourman/qbs/issues/95)) ([1dee602](https://github.com/apourman/qbs/commit/1dee602e3ca84821eae5ef4ca778c0d4159f6db0))
* redesign the backlog UI as a kanban board with Markdown notes ([#96](https://github.com/apourman/qbs/issues/96)) ([bc7c4f2](https://github.com/apourman/qbs/commit/bc7c4f292953349410e3c2a5dcbd9920b5062730))

## [0.31.0](https://github.com/apourman/qbs/compare/v0.30.0...v0.31.0) (2026-10-25)


### Features

* run ship-staged's final review right before merging ([#93](https://github.com/apourman/qbs/issues/93)) ([f576db6](https://github.com/apourman/qbs/commit/f576db666fc2f64d7f5b59f7dee14e474d3daea8))

## [0.30.0](https://github.com/apourman/qbs/compare/v0.29.0...v0.30.0) (2026-10-24)


### Features

* add live-testing approval gate before ship-staged opens a PR ([#91](https://github.com/apourman/qbs/issues/91)) ([2897086](https://github.com/apourman/qbs/commit/28970861ef29d10d1ae98abe99b5734bf4b3e463))

## [0.29.0](https://github.com/apourman/qbs/compare/v0.28.0...v0.29.0) (2026-10-23)


### Features

* add backlog-session skill to start a session on one backlog item ([#89](https://github.com/apourman/qbs/issues/89)) ([2509f08](https://github.com/apourman/qbs/commit/2509f0883329a16a6370a78f19b9fc99ce46e4b1))

## [0.28.0](https://github.com/apourman/qbs/compare/v0.27.0...v0.28.0) (2026-10-21)


### Features

* write and publish patch notes when promoting staging in ship-staged ([#87](https://github.com/apourman/qbs/issues/87)) ([c210ede](https://github.com/apourman/qbs/commit/c210edec69e3c91747fe4a8a2480ff7f88fc4618))

## [0.27.0](https://github.com/apourman/qbs/compare/v0.26.0...v0.27.0) (2026-10-21)


### Features

* run a final code review and ponytail review in ship-staged ([#85](https://github.com/apourman/qbs/issues/85)) ([3dcb7c0](https://github.com/apourman/qbs/commit/3dcb7c0799267fd43b2c578dc4b667c3d8ceafc6))

## [0.26.0](https://github.com/apourman/qbs/compare/v0.25.1...v0.26.0) (2026-10-21)


### Features

* show item numbers in the backlog UI list ([#83](https://github.com/apourman/qbs/issues/83)) ([86355b0](https://github.com/apourman/qbs/commit/86355b0cd33ce772e9879552a5aac6ec8268d940))

## [0.25.1](https://github.com/apourman/qbs/compare/v0.25.0...v0.25.1) (2026-10-21)


### Bug Fixes

* make ship-staged invoke update-docs instead of hand-editing docs ([#81](https://github.com/apourman/qbs/issues/81)) ([fbbef28](https://github.com/apourman/qbs/commit/fbbef28fcc010d19d66f8b537e131e2f288effcb))

## [0.25.0](https://github.com/apourman/qbs/compare/v0.24.0...v0.25.0) (2026-10-21)


### Features

* sync in-flight feature branches with staging in ship-staged ([#79](https://github.com/apourman/qbs/issues/79)) ([4c46e98](https://github.com/apourman/qbs/commit/4c46e98036585b174566435ccf9bd3ce733dc8bd))

## [0.24.0](https://github.com/apourman/qbs/compare/v0.23.0...v0.24.0) (2026-10-21)


### Features

* run update-docs when shipping and keep backlog items current ([#77](https://github.com/apourman/qbs/issues/77)) ([cecdd26](https://github.com/apourman/qbs/commit/cecdd261f538f94e2592bc8b4d96073264adffb3))

## [0.23.0](https://github.com/apourman/qbs/compare/v0.22.0...v0.23.0) (2026-10-21)


### Features

* add project backlog served by qbs backlog ([#75](https://github.com/apourman/qbs/issues/75)) ([657f2f0](https://github.com/apourman/qbs/commit/657f2f0ff91e8dae8ea673eb64897a1ecb04e02a))

## [0.22.0](https://github.com/apourman/qbs/compare/v0.21.0...v0.22.0) (2026-10-21)


### Features

* add update-docs skill to sync docs, specs, research, and artifacts with session work ([#73](https://github.com/apourman/qbs/issues/73)) ([d4390cd](https://github.com/apourman/qbs/commit/d4390cde16fd76d92b54a36712df472c85c3b30e))

## [0.21.0](https://github.com/apourman/qbs/compare/v0.20.0...v0.21.0) (2026-10-21)


### Features

* save goal prompts beside their plans for resuming ([#71](https://github.com/apourman/qbs/issues/71)) ([f750fbc](https://github.com/apourman/qbs/commit/f750fbc79c4a68033527035b4619926df8d19bf1))

## [0.20.0](https://github.com/apourman/qbs/compare/v0.19.0...v0.20.0) (2026-10-21)


### Features

* write goal plans to files and scope goal testing to touched code ([#69](https://github.com/apourman/qbs/issues/69)) ([3db035f](https://github.com/apourman/qbs/commit/3db035fd12cce53129c241c25232a6a54cc198ed))

## [0.19.0](https://github.com/apourman/qbs/compare/v0.18.0...v0.19.0) (2026-10-20)


### Features

* clean up shipped worktrees in ship-staged ([#67](https://github.com/apourman/qbs/issues/67)) ([f78895f](https://github.com/apourman/qbs/commit/f78895fa87705cc1f44852161ac3e1584e0be70b))

## [0.18.0](https://github.com/apourman/qbs/compare/v0.17.0...v0.18.0) (2026-10-20)


### Features

* replace ship-current-changes with ship-staged ([#65](https://github.com/apourman/qbs/issues/65)) ([68d433c](https://github.com/apourman/qbs/commit/68d433c1bc9e91121653bc5978ecaf01022ea678))

## [0.17.0](https://github.com/apourman/qbs/compare/v0.16.0...v0.17.0) (2026-10-20)


### Features

* write goal plans to spec files and paste a short pointer prompt ([#63](https://github.com/apourman/qbs/issues/63)) ([c8caf69](https://github.com/apourman/qbs/commit/c8caf69bfab12b44b89cff48f6efc338cac29181))

## [0.16.0](https://github.com/apourman/qbs/compare/v0.15.0...v0.16.0) (2026-10-10)


### Features

* keep published artifacts mirrored in .artifacts/ ([#61](https://github.com/apourman/qbs/issues/61)) ([e4abbb5](https://github.com/apourman/qbs/commit/e4abbb5c16640135ac46fdbb598374b739ecd105))

## [0.15.0](https://github.com/apourman/qbs/compare/v0.14.1...v0.15.0) (2026-10-08)


### Features

* add .artifacts/ as shared local context ([#59](https://github.com/apourman/qbs/issues/59)) ([97fc966](https://github.com/apourman/qbs/commit/97fc96677a3eddfe4b9a7c0d3a4cb0aa9cf24fb1))

## [0.14.1](https://github.com/apourman/qbs/compare/v0.14.0...v0.14.1) (2026-10-08)


### Bug Fixes

* treat .specs and .research as shared primary-checkout context ([#57](https://github.com/apourman/qbs/issues/57)) ([11fc34a](https://github.com/apourman/qbs/commit/11fc34a3bb555eb24a938b244ce2353babdca4b8))

## [0.14.0](https://github.com/apourman/qbs/compare/v0.13.1...v0.14.0) (2026-10-06)


### Features

* bundle ponytail skills and sync shared instructions globally ([#55](https://github.com/apourman/qbs/issues/55)) ([7cee67e](https://github.com/apourman/qbs/commit/7cee67ed35d13ce1d20667cc4332e1680ea7e32a))

## [0.13.1](https://github.com/apourman/qbs/compare/v0.13.0...v0.13.1) (2026-10-02)


### Bug Fixes

* **release:** include docs in release notes ([#53](https://github.com/apourman/qbs/issues/53)) ([06ddd4e](https://github.com/apourman/qbs/commit/06ddd4e4d5e40a502f2fc677512afc0232a4f669))


### Documentation

* separate goal prompt from command ([#52](https://github.com/apourman/qbs/issues/52)) ([6443fc6](https://github.com/apourman/qbs/commit/6443fc654834c0e2aab19458aec826dfdae910ad))

## [0.13.0](https://github.com/apourman/qbs/compare/v0.12.0...v0.13.0) (2026-10-02)


### Features

* add whole-spec goal skill ([#50](https://github.com/apourman/qbs/issues/50)) ([6030ca2](https://github.com/apourman/qbs/commit/6030ca2a7c524109c45d4e8005c0d5d94fd57e8f))

## [0.12.0](https://github.com/apourman/qbs/compare/v0.11.0...v0.12.0) (2026-10-01)


### Features

* bundle skills and refresh them during sync ([#48](https://github.com/apourman/qbs/issues/48)) ([a549a13](https://github.com/apourman/qbs/commit/a549a13c879eda7bcf9db913a800b685f94c19b9))

## [0.11.0](https://github.com/apourman/qbs/compare/v0.10.0...v0.11.0) (2026-09-30)


### Features

* add goal-ticket skill ([#46](https://github.com/apourman/qbs/issues/46)) ([2cf80dc](https://github.com/apourman/qbs/commit/2cf80dc9d5f52a576e302100997210e7907bc119))

## [0.10.0](https://github.com/apourman/qbs/compare/v0.9.4...v0.10.0) (2026-09-30)


### Features

* sync global skills and agents ([#44](https://github.com/apourman/qbs/issues/44)) ([3d1c7f4](https://github.com/apourman/qbs/commit/3d1c7f438c9ef6c591d1ed58c328b9b660b76252))

## [0.9.4](https://github.com/apourman/qbs/compare/v0.9.3...v0.9.4) (2026-09-27)


### Bug Fixes

* normalize skill model invocation ([#41](https://github.com/apourman/qbs/issues/41)) ([5e24c90](https://github.com/apourman/qbs/commit/5e24c90737fc81a57f0a3d30ebaa04c758e57933))

## [0.9.3](https://github.com/apourman/qbs/compare/v0.9.2...v0.9.3) (2026-09-19)


### Bug Fixes

* keep repository context local ([e41129d](https://github.com/apourman/qbs/commit/e41129d4771887388cead58c51e615604478714b))

## [0.9.2](https://github.com/apourman/qbs/compare/v0.9.1...v0.9.2) (2026-09-19)


### Bug Fixes

* keep qbs init workspace files minimal ([#37](https://github.com/apourman/qbs/issues/37)) ([fef63f9](https://github.com/apourman/qbs/commit/fef63f9639ba13f610a4b45b20f0ee71895e76a5))

## [0.9.1](https://github.com/apourman/qbs/compare/v0.9.0...v0.9.1) (2026-09-19)


### Bug Fixes

* trigger release ([7638dd8](https://github.com/apourman/qbs/commit/7638dd809778e8ad15d461b5015bdb4352f02c6a))

## [0.9.0](https://github.com/apourman/qbs/compare/v0.8.0...v0.9.0) (2026-09-19)


### Features

* add ticket-level dispatch approvals ([2bf1bf2](https://github.com/apourman/qbs/commit/2bf1bf20c0de9ed5f5b8bf43d7b2cd35f5f6cf1d))

## [0.8.0](https://github.com/apourman/qbs/compare/v0.7.0...v0.8.0) (2026-09-19)


### Features

* use Luna for economy dispatch ([d0e3082](https://github.com/apourman/qbs/commit/d0e3082e613ce82d27504bc83fbb4cd1e73f8c09))

## [0.7.0](https://github.com/apourman/qbs/compare/v0.6.1...v0.7.0) (2026-09-19)


### Features

* document per-spec future-work backlogs ([#27](https://github.com/apourman/qbs/issues/27)) ([9a4d8c7](https://github.com/apourman/qbs/commit/9a4d8c7f4a41f607ca4fa2627cba52f0518f9ea3))

## [0.6.1](https://github.com/apourman/qbs/compare/v0.6.0...v0.6.1) (2026-09-19)


### Bug Fixes

* keep to-spec from creating tickets ([#25](https://github.com/apourman/qbs/issues/25)) ([5f93247](https://github.com/apourman/qbs/commit/5f932471957acb34278e72b61b43857099007f17))

## [0.6.0](https://github.com/apourman/qbs/compare/v0.5.0...v0.6.0) (2026-09-19)


### Features

* define implement-spec delivery contract ([#23](https://github.com/apourman/qbs/issues/23)) ([4e3973b](https://github.com/apourman/qbs/commit/4e3973b8b2b6c3deb08e618f0f3877e0b6edb6b9))

## [0.5.0](https://github.com/apourman/qbs/compare/v0.4.1...v0.5.0) (2026-09-19)


### Features

* make local-first triage the default ([168d800](https://github.com/apourman/qbs/commit/168d8006363b3f652921bcff268a1739df52d5c6))

## [0.4.1](https://github.com/apourman/qbs/compare/v0.4.0...v0.4.1) (2026-09-19)


### Bug Fixes

* keep curated skills global ([#19](https://github.com/apourman/qbs/issues/19)) ([2502a5f](https://github.com/apourman/qbs/commit/2502a5fb72bf7d739c5c8c273ad4f568741604b3))

## [0.4.0](https://github.com/apourman/qbs/compare/v0.3.0...v0.4.0) (2026-09-19)


### Features

* add model selection and confidence gates ([#17](https://github.com/apourman/qbs/issues/17)) ([8cc95ef](https://github.com/apourman/qbs/commit/8cc95ef4dc76e344ee48c243e02121be8b58231e))

## [0.3.0](https://github.com/apourman/qbs/compare/v0.2.0...v0.3.0) (2026-09-18)


### ⚠ BREAKING CHANGES

* remove qbs provision, task, tasks, and task remove commands

### Features

* remove standalone worktree commands ([#15](https://github.com/apourman/qbs/issues/15)) ([f9560a2](https://github.com/apourman/qbs/commit/f9560a20924fc607b05cf68c5ea6ce452837151a))

## [0.2.0](https://github.com/apourman/qbs/compare/v0.1.1...v0.2.0) (2026-09-18)


### Features

* auto-merge release pull requests ([#12](https://github.com/apourman/qbs/issues/12)) ([9b6b884](https://github.com/apourman/qbs/commit/9b6b884351d674c184d325a69ad400b0206973ef))

## [0.1.1](https://github.com/apourman/qbs/compare/v0.1.0...v0.1.1) (2026-09-18)


### Bug Fixes

* make all skills implicitly invocable ([#10](https://github.com/apourman/qbs/issues/10)) ([e39bedc](https://github.com/apourman/qbs/commit/e39bedc55f12418c6bca7fa202caa5e7a3850c3d))

## [0.1.0](https://github.com/apourman/qbs/compare/v0.0.3...v0.1.0) (2026-09-18)


### Features

* provision project engineering configuration ([#8](https://github.com/apourman/qbs/issues/8)) ([e472859](https://github.com/apourman/qbs/commit/e4728598de08555172fa80df3daf3361b51da06a))

## [0.0.3](https://github.com/apourman/qbs/compare/v0.0.2...v0.0.3) (2026-09-18)


### Bug Fixes

* keep skill sync global-only ([#7](https://github.com/apourman/qbs/issues/7)) ([1d0bedb](https://github.com/apourman/qbs/commit/1d0bedb27956b5fd4756b4869bbbe97e27d95af3))
* make release version check executable ([3cbd6c7](https://github.com/apourman/qbs/commit/3cbd6c71c509016ab35db36d63ff86042a4c9bea))

## [0.0.2](https://github.com/apourman/qbs/compare/v0.0.1...v0.0.2) (2026-09-17)


### Bug Fixes

* repair release publishing and install version reporting ([#4](https://github.com/apourman/qbs/issues/4)) ([9d5cc9a](https://github.com/apourman/qbs/commit/9d5cc9a4c9ecac7b2f43deabf5db0c44d6dedfbb))

## 0.0.1 (2026-09-17)


### Features

* automate releases and harden skill sync ([828332c](https://github.com/apourman/qbs/commit/828332c9c15640e43bda84296ba6622c96965f15))


### Bug Fixes

* use shared Codex skill directory ([#3](https://github.com/apourman/qbs/issues/3)) ([c855d78](https://github.com/apourman/qbs/commit/c855d78815f53d7fd6e25bd4fc44405dd87ca15a))
