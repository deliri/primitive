# Primitive v2026.1.542

`filestore.WalkIncludingStart` delivers the starting directory first, then
streams its descendants in native directory order. The first observation
comes from the held directory descriptor. Returning a skip directive there
leaves the descendants unread.
