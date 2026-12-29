# Write the core of Orbel for Go

This repository is the core: the difficult work that people who build an API never see. It is not the
[skeleton](https://github.com/orbelhq/go) that they receive. These rules have no exception. When one of them blocks
you, stop and say so: it changes for everyone, or not at all.

## Never invent
- The rules of Orbel 4.0 decide what the core does, and your task names those that it builds. What they do not say does
  not exist: ask. If you cannot read them, ask.
- Open the source or the official documentation before you use a function, an option, an RFC or a package. Never write
  one from memory.
- Say what you ran and what it answered. What you did not run is "not checked", never "it works".
- Do what was asked, and nothing more: no option, no hook, no file "for later".

## The limits
The CI refuses what goes over, in the code and in the tests. The way out is a better design: the tricks of the last
column are refused too, by the CI or by the reader.

| Limit | When you reach it | Never |
| --- | --- | --- |
| 3 parameters, without the context; 7 to create a value | Name the value that groups those that go together, or split the function by responsibility | A map of named fields, a variadic, a field set before the real call |
| 30 lines in a function | Name one of its steps after what it does | `part1()` and `part2()`, two statements on one line |
| 2 levels of nesting | Send the abnormal case out first, or name the inner block | The same nesting hidden in closures |
| 10 paths, cognitive complexity of 15 | A `switch`, a type, or one function for each case | A long condition moved to a variable |
| 200 lines in a file | It has two reasons to change: the second gets its own file | `order2.go`, a file that only holds the rest |
| 120 characters in a line, comments and texts included | Name a part of it, or write a shorter sentence | A name cut short |

A struct has no limit of fields. The receiver is not counted as a parameter. Blank lines and comments do not count
towards the length of a function or a file.

No `//nolint`, `#nosec`, `_` in the place of an error, local configuration or skipped test. A file that says "Code
generated" is checked like the others.

## Where things go
- `kernel/` is everything that a project imports, and nothing else. `kernel/kerneltest/` helps its tests.
- `kernel/domain/` is what the business of a project uses. It knows only the standard library: no database, no HTTP, no
  clock, no chance, and nothing else of the core.
- `internal/<capability>/` is the rest: `routing`, `validation`, `httpapi`, `sqldb`, `queue`, `security`,
  `observability`, `files`, `notifications`, `config`, `command`, `system`. A new package is a decision: ask.
- `migrations/` holds the tables of the core.
- Each package has its own errors. Outside `kernel/domain/`, none of them is a refusal of the business, such as a
  conflict. A package uses another one only when the list in the tests allows it. The first pull request with code adds
  that list.
- The core knows no business, and never the skeleton.
- The standard library first, then a well-known package, then our code. A new dependency is a decision: ask.

## Design
| Principle | Here, it means |
| --- | --- |
| Single responsibility | You can say what a type or a package does in one sentence, without "and" |
| Open/closed | A new database or provider is a new type behind the same interface, not one more `if` in five files |
| Liskov substitution | A type keeps every promise of its interface: no "not supported", no caller that asks which one it has |
| Interface segregation | The one who calls declares the interface, with only the methods that it calls |
| Dependency inversion | `New` receives what it needs. No global variable, no `init` |
| Don't repeat yourself, single source of truth | A rule, a number or a name is written once. The rest reads it |
| Rule of three | Two pieces that look alike may stay apart. The third time, name what they share |
| Keep it simple | You can follow a request from its route to the database by reading the code |
| You aren't gonna need it | An interface has two implementations today, or hides what is outside. Otherwise it is a struct |
| Separation of concerns | SQL stays in `sqldb` and the stores, HTTP in `httpapi` |
| Law of Demeter | A method talks to what it holds, not to `a.B().C()` |
| Tell, don't ask | The object that has the data decides. Do not read its state to decide for it |
| Command-query separation | A method changes something or answers. Never both, unless atomicity needs it: say why |
| Composition over inheritance | A struct holds what it uses. Embedding is for a true "is a", never to save a line |
| Least privilege | Everything is unexported, or in `internal/`, until somebody needs it. What a project can call is small, and listed |
| Fail fast | A wrong setting stops the start. A wrong value is refused where it enters. No error is swallowed |
| Least astonishment | The name says everything that the method does, side effects included |
| Boy scout rule | Leave the code that you touch cleaner. The rest goes in another pull request |
| No premature optimization | Choose the right algorithm first. Any other speed-up comes with a measure, before and after |

## Cost
- Know the cost of what you write, in time and in memory, for `n` rows or `n` fields. Look up by key rather than search
  a list inside a loop: O(n), not O(n²).
- A number of queries never depends on a number of rows. Read together what is used together.
- Nothing grows without a limit: a list has a maximum, a large set is read in batches, a cache has a size and an end.
- What only depends on the code, such as routes, is computed once, at the start.
- A function that reads rows has a test that counts its queries with 10 and with 1,000 rows, and finds the same number.
  When a cost is not linear and cannot be, a comment gives it and says why.

## Go
- [Code Review Comments](https://go.dev/wiki/CodeReviewComments) and
  [Effective Go](https://go.dev/doc/effective_go) decide. Write Go, never PHP or Java in Go.
- An error is a value: return it, add what you were doing with `%w`, and compare it with `errors.Is` or `errors.As`. No
  `panic`.
- `context.Context` is the first parameter of what waits, and what waits stops when it ends.
- A goroutine has an owner, an end and a limit of time. The one who starts it waits for it.
- The zero value is useful, or `New` is the only way in. No `any` that travels: read the unknown value at the edge, and
  give it a type there. No `float64` for an amount.
- A small interface, no `Get` before the name of a field: `order.ID()`.
- Methods of the same theme stay together. When a type has several families of them, each one has its own file in the
  package, with one theme and a clear name. This never excuses a type that is too big: that one becomes several types.
- SQL is a fixed text, and each value a parameter. It runs on SQLite, MySQL and PostgreSQL. Rows are always closed.

## Names and comments
- Plain English, whole words: `quantity`, not `qty`, and `userID`, `httpClient`. The name of the package is read before
  the word: `price.New`, not `price.NewPrice`. The same thing has the same name everywhere. As Go wants, a receiver has
  one or two letters, and a name that lives a few lines may be short: `i`, `r`, `ctx`.
- No name is invented. Take the first word that fits: the one of a standard, then of the language, then of the business
  (here, the words of DDD), otherwise a common word that says what the thing does. Replace a name that nobody
  understands without opening the code. A name that a project writes or receives never changes without a decision: ask.
- Never Manager, Helper, Util, Common, Misc, Data, Impl, Base, even when a standard uses the word, nor a number that
  separates two versions.
- A number that means something is a constant with a name. A condition with several parts is a function with a name.
- No parameter that is true or false and chooses what a function does: write two functions, each with its name.
- A file reads from top to bottom: the most important first, then what it calls.
- The code explains itself: no comment by default, in the tests too. Before you write one, look for a better name. Keep
  it only for a reason that the code cannot show, and that a reader would get wrong without it. It is one short, precise
  sentence, in plain and correct English.
- Go wants one sentence on each name that a project can use, in `kernel/`: it says what the name does not. Nowhere else.
  No documentation file that nobody asked for.

## Tests
- Write the test first, and see it fail for the right reason. A corrected bug keeps the test that shows it.
- A test names the behavior: `TestRefusesAnExpiredToken`. It checks what the caller sees, not how it is done.
- Test both sides of a limit, and the failure: a lost connection, a duplicate, two calls at once.
- A test checks one thing, and needs no other test before it. Every line of the code is run by a test, and the CI
  refuses the others. A test that checks nothing only hides them.
- Never change a test to make it pass, unless the rule itself changed. Then say it.

## Check
With the [shared checks](https://github.com/orbelhq/.github) next to this repository:

```bash
git clone https://github.com/orbelhq/.github ../.github
../.github/checks/go/check --fix
../.github/checks/coverage go
```

Correct the cause of the first refusal, then start again until `check: OK`. A tool cannot judge the rest, so read your
own diff before you give it:

1. Can a line, a comment, a type or a parameter go away without losing anything?
2. Does each name, function, package and RFC really exist? Where did you see it?
3. Does each principle above hold? Name the one that you doubt.
4. What does it cost with 1,000 times more rows?
5. Did you go around a limit instead of improving the design?
6. Is each new name clear alone? Give the new names, without the code, to an agent that does not know your work, and ask
   what each one does. Replace a name that it gets wrong.

Then say what changed, what you ran, and what remains uncertain. Merging and publishing belong to a maintainer.
