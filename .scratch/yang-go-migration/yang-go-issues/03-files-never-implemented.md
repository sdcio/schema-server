# Files that are never implemented

Status: implemented in yang-go
Blocked by: 01, 02

## What

The caller can name files that must not be implemented, but may be used if an import or include needs them. They are never promoted. Under `Tolerant`, an augment into such a module and a deviation of it are skipped with a warning, and a leafref into it has no target, with the existing warning. Today a deviation of an import-only module is an error.

## Done when

- A test for each of the three references.
- An excluded file that nothing needs is not read as a module.
- An excluded module that has deviations itself does not stop the compilation when it is imported; they are not applied.
