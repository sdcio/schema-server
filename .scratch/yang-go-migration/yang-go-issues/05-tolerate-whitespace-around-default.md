# Tolerate whitespace around a default

Status: implemented in yang-go
Blocked by: none

## What

`sonic-asic-sensors.yang` line 27 has the default `"10 "` for an integer. Under `Tolerant`, if a default is invalid but valid without the whitespace around it, use the trimmed value and report a warning. A string type is not affected, because the default is valid there.

## Done when

- The SONiC models compile under `Tolerant`, and the default is `10`.
- `Strict` still gives `InvalidDefault`.
