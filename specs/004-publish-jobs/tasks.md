# Tasks for 004: Publish jobs to the Discord forum

The issues are the source of truth, and GitHub holds their status. This file
lists them in dependency order so the plan can be read in one place. The
numbers are filled in when the issues are created on GitHub.

- #49
  ADR-005: forum tags and post limits
  Size S. Milestone M2. Blocked by: none.
- #50
  PostRenderer: Job to title, body and tags (golden tests)
  Size M. Milestone M2. Blocked by: #38, #41, #188,
  #49.
- #51
  PublishJob use case
  Size M. Milestone M2. Blocked by: #39, #50, #201.
- #48
  ADR-004: Discord library or none
  Size M. Milestone M2. Blocked by: #106.
- #52
  Discord session: connect, reconnect, shutdown, probe
  Size M. Milestone M2. Blocked by: #48, #44.
- #53
  Forum publisher with applied tags and retry
  Size M. Milestone M2. Blocked by: #52, #50.
- #54
  SyncTags use case and the Discord tag adapter
  Size M. Milestone M2. Blocked by: #52, #49.
- #55
  Slash-command framework with maintainer permission
  Size M. Milestone M2. Blocked by: #52, #45.
- #56
  Command /vacant setup
  Size S. Milestone M2. Blocked by: #54, #55.
- #57
  Runbook: create the Discord application, forum and permissions
  Size S. Milestone M2. Blocked by: #49.
- #58
  In-process end-to-end: fake source to fake forum
  Size S. Milestone M2. Blocked by: #40, #51.
- #60
  Command /vacant preview
  Size S. Milestone M2. Blocked by: #50, #55.
- #59
  M2 architecture review
  Size S. Milestone M2. Blocked by: #53, #54, #56,
  #57, #58, #199, #200, #202, #204, #203,
  #201.
- #232
  Forum tag display names come from the locale bundle
  Size M. Milestone M2. Blocked by: #59, #230.
- #233
  Wire the Discord commands and the publisher at start
  Size M. Milestone M2. Blocked by: #59, #230, #232.
- #246
  Publication and search of jobs from outside Brazil: title prefix, tags,
  notification roles, salary label and order, configuration keys
  Size M. Milestone M3. Blocked by: #243.
- #262
  Jobs that are gone: how a source says it, the marker, closing, locking or
  deleting the post, search, permission
  Size M. Milestone M3. Blocked by: #246.
- #103
  Mark jobs as gone and decide the action on each post
  Size M. Milestone M3. Blocked by: #262, #51, #39.
- #247
  Post title prefix and the 20 forum tags
  Size M. Milestone M3. Blocked by: #246, #244.
- #261
  Post salary line and order of publication by salary kind
  Size S. Milestone M3. Blocked by: #246, #244.
- #263
  Command names and the default language follow the language of the server
  Size M. Milestone M3. Blocked by: #262.
- #297
  Names of the commands and of their choices in both bundles, with their tests
  Size S. Milestone M3. Blocked by: #263.
- #265
  Close, lock or delete the post of a job that is gone
  Size M. Milestone M3. Blocked by: #262, #103, #53,
  #56.
- #276
  Administrative commands only for administrators of the server
  Size S. Milestone M3. Blocked by: none.
- #277
  One standard emoji for each of the 20 forum tags
  Size S. Milestone M3. Blocked by: none.
- #278
  Administrative commands only for administrators, without the maintainer role
  Size S. Milestone M3. Blocked by: #276, #245.
- #279
  Standard emoji on the forum tags
  Size S. Milestone M3. Blocked by: #277.
- #280
  Server configuration by command and notification roles managed by the bot
  Size M. Milestone M3. Blocked by: #276, #277.
- #289
  Store the setup record and the notification role records
  Size S. Milestone M3. Blocked by: #72, #280, #303.
- #298
  Register the commands in the language of the server
  Size M. Milestone M3. Blocked by: #263, #289, #297.
- #299
  Command /vacant setup: the options, the record and the gate on the other
  commands
  Size M. Milestone M3. Blocked by: #278, #289, #297,
  #298, #232.
- #331
  Command /vacant setup: create the forum when none is given
  Size S. Milestone M3. Blocked by: #299.
- #332
  Command /vacant setup: register the commands at the end of setup
  Size S. Milestone M3. Blocked by: #299.
- #333
  Command /vacant setup: change the locale and rename the tags
  Size S. Milestone M3. Blocked by: #299.
- #251
  Notification roles: the mentions in posts
  Size S. Milestone M3. Blocked by: #246, #247, #280,
  #289, #298, #299.
- #339
  Notification roles: the commands that create and delete them, and the
  runbook
  Size M. Milestone M3. Blocked by: #278, #298, #299.
- #340
  Notification roles: rename them when the locale changes
  Size S. Milestone M3. Blocked by: #339, #333.
- #341
  Notification roles: /notify and /notificar for the members
  Size S. Milestone M3. Blocked by: #339, #298.
- #301
  Runbook and decision record notes after the configuration by command
  Size S. Milestone M3. Blocked by: #278, #281, #299,
  #331, #332, #333, #300.
- #395
  Wire the gone poster so that the running bot acts on the jobs that are gone
  Size S. Milestone M5. Blocked by: #265, #82.
- #108
  Edit the forum post when a job changes
  Size S. Milestone M6. Blocked by: #101.
- #433
  Post layout: title, body, contract labels, dates, links and summary
  Size S. Milestone M5. Blocked by: none.
- #434
  Rename the contract tags in place to the new labels
  Size S. Milestone M5. Blocked by: #433.
- #435
  New post title format
  Size S. Milestone M5. Blocked by: #433.
- #436
  New post body: blocks, role line, translated values and dates
  Size M. Milestone M5. Blocked by: #433.
- #437
  Short link labels and no link preview on posts
  Size S. Milestone M5. Blocked by: #436.
- #444
  Personal notification filters sent by direct message
  Size M. Milestone M5. Blocked by: none.
- #445
  Store the notification filters of each member
  Size M. Milestone M5. Blocked by: #444.
- #446
  Send a direct message to matching members after a job is published
  Size M. Milestone M5. Blocked by: #445.
- #447
  Command to set, see and delete the notification filters
  Size M. Milestone M5. Blocked by: #446.
- #448
  Remove the notification roles and their mentions
  Size M. Milestone M5. Blocked by: #447.
- #449
  Log channel for published and rejected jobs
  Size S. Milestone M5. Blocked by: none.
- #450
  Create and record the log channel in setup
  Size M. Milestone M5. Blocked by: #449.
- #451
  Log every published and rejected job with its reason
  Size M. Milestone M5. Blocked by: #450.
- #452
  Pinned guide post in the forum
  Size XS. Milestone M5. Blocked by: #433, #444.
- #453
  Publish and keep the pinned guide post
  Size S. Milestone M5. Blocked by: #452, #447, #436.
- #497
  Warn on onsite and hybrid posts outside Brazil
  Size S. Milestone M5. Blocked by: none.
- #498
  Filter notifications by Brazil or international jobs
  Size M. Milestone M5. Blocked by: none.
- #529
  Amend the feature specs for v0.2.0
  Size M. Milestone v0.2.0. Blocked by: none.
- #520
  /notify set shows all the filters in one message
  Size S. Milestone v0.2.0. Blocked by: #529.
- #524
  One log message per job, formatted like a forum post
  Size S. Milestone v0.2.0. Blocked by: #529.
- #525
  Log forum with one post per source
  Size M. Milestone v0.2.0. Blocked by: #524, #529.
- #527
  The post summary uses all the room left in the message
  Size M. Milestone v0.2.0. Blocked by: #529.
- #530
  Members choose whether to get jobs with missing data, and the forum needs
  a minimum
  Size M. Milestone v0.2.0. Blocked by: #526, #529.
- #531
  Count active subscribers and delivered notifications
  Size S. Milestone v0.2.0. Blocked by: #525, #526, #529.
- #538
  Members can mute sources in their notifications
  Size S. Milestone v0.2.0. Blocked by: #520, #529, #530.
- #522
  Review the pt-BR text of the pinned guide post
  Size XS. Milestone v0.2.0. Blocked by: none.
- #545
  Send the notification confirmation on the first filter value
  Size S. Milestone v0.2.0. Blocked by: #520.
- #562
  Matched filters and separation in job direct messages
  Size XS. Milestone v0.2.0. Blocked by: none.
- #563
  Show the matched filters and separate job direct messages
  Size S. Milestone v0.2.0. Blocked by: #562.
- #566
  SQL does not match a stack filter outside data, AI and DBA
  Size S. Milestone v0.2.0. Blocked by: #532.
- #572
  A failed setup leaves the forum tags renamed to the new locale
  Size S. Milestone v0.2.0. Blocked by: #532.
- #589
  Say in /notify show that mutes alone receive nothing
  Size XS. Milestone v0.2.0. Blocked by: #562.
