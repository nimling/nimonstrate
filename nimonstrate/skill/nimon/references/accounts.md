# Accounts and platforms

```
account list                                               every account, its platform, mode and the browser it runs in
account show <name>                                        one account, and whether a username and a password are stored
account add <name> --platform <name> [--user-env <VAR> --pass-env <VAR> | --pass-stdin] [--browser auto --mode read --pause 3s --operations a,b --local]
account set <name> [the flags of add]                      change the settings, or store the credentials again
account remove <name> [--profile]                          the account, its credentials and its kept session; --profile also removes the sign in
account login <name>... [--headed --wait 5m]               sign in from the stored credentials, or by hand in one browser nothing drives
account status <name>                                      signed in, or stopped by a check that needs a person
account open <name> [url]                                  the session of the account, named account-<name>
account run <name> <operation> [arg=value]...              an operation of the platform, in the session of the account
account close <name>                                       the session and its browser; the login stays
platform list                                              linkedin, reddit, x, facebook and the platforms of your own
platform show <platform>                                   its pages with the url each matches, its operations with mode and args
index [url] [--account <name>] [--page <name>]             read the open page with the reader its platform has for it
```

An account is a sign in on a platform that nimon keeps and runs headless. Every account lives in one browser, as a tab of it: the session `accounts` holds that browser and the profile `accounts` they all share, stored in the store of the home folder, and each account is the session `account-<name>`, a tab that every other command reaches with `--session account-<name>`. Closing an account closes its tab, and the browser ends with the last account in it. The settings live in `~/.nimon/accounts.yaml`, and in `.nimon/accounts.yaml` of the working folder for `--local`, where an account of the same name takes over. The file never holds the username or the password: both go to the OS keychain under the service `nimon`, and to a `0600` file under `~/.nimon/accounts/` only on a machine with no keychain. On a terminal `account add` and `account set` ask for the username and then the password, the password hidden; otherwise the password comes from `--pass-env` or `--pass-stdin`, never from a flag value. A blank password leaves the account to sign in by hand.

Each time an account is seen signed in, by `account login`, `account status` or a run that ends signed in, the cookies its platform holds are kept beside the profile: sealed with AES-GCM in `~/.nimon/accounts/<name>.session`, the key only in the keychain under `account-<name>-session`, so the tokens are never readable on disk. `account show` prints when they were last kept as `kept`. A machine with no keychain keeps none. When the profile no longer signs the account in, `account login` and `account run` put the kept cookies back first, and a run then goes once more. A session the platform ended on its side stays ended, and the account is signed in by hand again.

`browser: auto` is the browser nimon runs, the default browser of the machine unless `NIMON_BROWSER` names another, and `account show` prints it as `runs`. `account login` works headless: it reuses the login kept in the profile, then the kept session, then fills the stored username and password into the login page of the platform. When that cannot finish, or with `--headed`, the login pages of the accounts named open as tabs of one browser that nimon starts plainly on the shared profile and does not drive, since a platform refuses a sign in from a browser a tool controls. A person signs in there and quits that browser; nimon then opens the profile headless and prints which accounts are signed in. `account login linkedin x facebook --headed` signs several in at one sitting. A read through `account run` never opens a window: it fails with exit 4 when the account is not signed in and the kept session does not sign it in either. A platform that refuses a headless browser says `window: true`, as `reddit` does: its accounts then run the shared browser with a window, in the background, and the other accounts use that same browser.

`mode` is the most an account may do, `read` by default, and `operations` narrows it to the ones listed. `pause` is the least time between two pages the account opens, so a platform is read at the pace of a person.

A platform says where to sign in, how to tell a signed in page and a page stopped by a check, the pages it can read and the operations it runs. `linkedin`, `reddit`, `x` and `facebook` are built in. A read operation opens its url, scrolls when the page loads more, reads the page and prints `{account, platform, operation, page, url, signed_in, count, file, data}`; the same data is written to `<store>/<host>/data/<route>/<platform>-<page>.md`, where `data list` finds it. An operation that posts, comments, reacts, votes or messages has `mode: post`, is refused with exit 3 unless the account's mode allows it, and hands its goal to `auto --post`. A platform that answers with a check for a person is reported with exit 3 and is not worked around.

`index` reads whatever page a session is on with the reader its url matches, a linkedin company, a reddit thread, an x profile or a facebook page, so a page reached by clicking is read the same way as one an operation opened.

A platform of your own is a folder `<name>/` under `.nimon/platforms/` of the working folder, or `~/.nimon/platforms/`, holding `platform.yaml` and one `.js` file per page reader. A folder named as a built in platform replaces it.

```yaml
name: intranet
about: the staff pages
hosts: [intra.example.com]
home: https://intra.example.com/
login:
  url: https://intra.example.com/login
  user: "css=#user"
  pass: "css=#pass"
  submit: "css=button[type=submit]"
signed_in: "!!document.querySelector('#me')"
blocked: "document.title === 'Verify'"
pages:
  - {name: people, about: who works here, match: "^/people", read: people.js}
operations:
  - name: people
    about: the staff of one team
    args: [{name: team, about: the team, required: true}]
    url: https://intra.example.com/people?team=${team}
    scroll: 2
    page: people
  - name: announce
    about: post an announcement
    mode: post
    args: [{name: text, about: the announcement, required: true}]
    url: https://intra.example.com/news/new
    goal: "Write this announcement and publish it: ${text}"
```

`match` is a regular expression on the path and query of the url, and the first page that matches reads it. A reader is one javascript expression that gives an object or a promise of one, with the rows under `items` so they are counted; an object with `error` fails the read with that text. `${arg}` is escaped for the place it stands in, and a url that is one `${arg}` alone is opened as given.
