# Pending idiomcheck release notes

- Added the `consttype` rule with a suggested fix to report `const Foo = Bar("foo")` declarations that can be written with an explicit left-hand side type (`const Foo Bar = "foo"`).
