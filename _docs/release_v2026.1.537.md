# Primitive v2026.1.537

`gotoolchain.SSAUnitView.ArgumentOperand` now analyzes the call frame and
unwraps the operand in separate steps. Its typed request, result and refusal
conditions stay the same.

Focused native race tests and semantic fuzzing passed. On Furnace, the
same stock NilAway invocation that exhausted the 6 GiB proof slot finished
with zero findings and a 1.5 GiB peak after the operand analysis changed.
