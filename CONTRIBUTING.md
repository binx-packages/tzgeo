# Contributing to tzgeo

Thanks for helping! tzgeo tells the time zone of a place on Earth, for BinX programs.

## Reporting a problem or an idea

Questions and open-ended ideas go to the [discussions board](https://github.com/orgs/binx-lang/discussions), shared by every BinX repository. For a bug or a concrete change, use the issue forms: they ask for what's needed to act on it (the smallest example, `binx --version`, your system). For a wrong answer, give the latitude, the longitude and the zone you expected. If [timezone-boundary-builder](https://github.com/evansiroky/timezone-boundary-builder) has it wrong too, the border is wrong in OpenStreetMap or in how its zones are put together, and it's best reported there. Search the issues first; it may already be there. A security problem goes to GitHub's private [Report a vulnerability](https://github.com/binx-packages/tzgeo/security/advisories/new) form, never a public issue.

## Pull requests

Every change comes with a test, and `./test.sh` passes: it runs the tests and requires every line of the package to run. Format with `binx fmt`, and say what changed in the README. A change that should be faster comes with `binx bench` before and after. tables/borders.bx is never edited by hand: change `tools/` and run it (the README says how).

For anything bigger than a fix, open an issue first. One pull request per change.

Everything else (how to behave, what makes a good change) is in the [BinX contributing guide](https://github.com/binx-lang/compiler/blob/main/CONTRIBUTING.md).

## License of contributions

The program is licensed under the [Apache License, Version 2.0](LICENSE), and the borders under the [Open Database License](LICENSE-ODbL.md). By sending a pull request, you agree that your contribution is licensed the same way (section 5 of the Apache license), including its patent grant. Only send code you wrote yourself, or code whose license allows it.
