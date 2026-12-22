package blankside

import _ "example.com/app/internal/actor/run" // want `layerdag: package "example.com/app/nib/actor/registry/blankside" \(layer 3\) must not import "example.com/app/internal/actor/run" \(layer 1\); use asynchronous Outbox/PubSub notifications for upward layer communication`
