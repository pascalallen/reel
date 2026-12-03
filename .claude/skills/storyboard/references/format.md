# Storyboard format

The full format of a reel storyboard. It is the same as the "Storyboard reference" in reel's README and is kept in step with it.


A storyboard is a YAML mapping. Unknown keys are rejected, and anchors, aliases and tags are not allowed. Text limits count characters.

## Top level

| Key | Meaning | Limit |
|---|---|---|
| `video` | Title of the video. Required. | 80 characters |
| `theme` | `ink` (dark) or `paper` (light). Optional, default `ink`. | |
| `scenes` | The Scenes, in order. Required. | 1 to 12 |

## Scenes

Each Scene is a mapping whose kind key holds its heading. Every heading is required and at most 60 characters.

| Kind | Keys | Shows | Limit |
|---|---|---|---|
| Title scene | `title`, `note` (optional) | A heading and a line under it: what the viewer will learn. | `note` 120 characters |
| Flow | `flow`, `lanes`, `groups`, `edges`, `steps` | Nodes in Lanes joined by Edges, revealed Step by Step. | see below |
| Points | `points`, `items` | A few short statements, revealed one at a time. | 1 to 5 items, 90 characters each |
| Outro | `outro`, `note` (optional) | The closing Scene; its last Frame is held. | `note` 120 characters |

## Flow

| Key | Meaning | Limit |
|---|---|---|
| `lanes` | A list of Lanes, top to bottom. A Lane is a list of Nodes, left to right, each written `id: Label`, as in `[cart: Cart, checkout: Checkout]`. An id starts with a lowercase letter, holds only lowercase letters, digits, `-` and `_`, and is unique in the Flow. | 1 to 3 Lanes, 1 to 6 Nodes per Lane, labels 24 characters |
| `edges` | A list of Chains: Node ids joined by `>`. `a>b>c` declares the Edges `a>b` and `b>c`. Optional. | at least two ids per Chain |
| `groups` | A list of `{label, nodes}`: a dashed outline around neighbouring Nodes of one Lane, for a bounded context or a layer. Optional. | 4 Groups, labels 28 characters, a Node in at most one Group |
| `steps` | The beats of the Flow. | 1 to 12 Steps |

## Step

| Key | Meaning | Limit |
|---|---|---|
| `focus` | What the Step draws attention to: a list of Chains, or one Chain. `a>b` focuses `a`, `b` and the Edge between them; `a` alone focuses one Node. | every Edge in a Chain must be declared in `edges` |
| `say` | The Caption shown during the Step. Required. | 120 characters, at most two lines on screen |
| `hold` | Extra time on screen after the Caption has been read, written `2s` or `1500ms`. Optional. | 0 to 10s |

## Rules an author trips on

- An Edge joins neighbouring Nodes in one Lane, or Nodes in adjacent Lanes. `a>c` with `b` between them, or an Edge from the first Lane to the third, is rejected.
- Only one direction can be drawn between two Nodes: `a>b` and `b>a` in one Flow is rejected.
- Every Node must be in some Step's `focus`: a Node that is never focused would never appear, so it is rejected.
- Focus on screen: a Node or Edge is hidden until a Step first focuses it, highlighted while focused, and dimmed once Focus moves on.
- How long a Step lasts: 0.8 s plus one second per 14 characters of its Caption, at least 2 s, then its `hold`. A Points item is timed the same way. A Title scene or an Outro lasts at least 3 s, counting its heading and note. The video ends on a 2.5 s still.
- Text within its character limit can still be too wide to draw; reel names the text and asks you to shorten it.


## A complete example

```yaml
video: How the order service places an order
theme: paper
scenes:
  - title: Place an order, end to end
    note: Follow one order from the cart to the warehouse
  - flow: From cart to warehouse
    lanes:
      - [cart: Cart, checkout: Checkout API, orders: Orders]
      - [payments: Payments, stock: Stock, warehouse: Warehouse]
    groups:
      - label: Order context
        nodes: [checkout, orders]
    edges:
      - cart>checkout>orders
      - checkout>payments
      - orders>stock>warehouse
    steps:
      - focus: [cart>checkout]
        say: The shopper sends the cart to the Checkout API.
      - focus: [checkout>payments]
        say: Payment is taken before the order exists.
      - focus: [checkout>orders]
        say: Only then is the order written.
      - focus: [orders>stock]
        say: Stock is reserved for fifteen minutes.
      - focus: [stock>warehouse]
        say: The warehouse picks and ships the reserved items.
        hold: 1s
  - points: Rules a newcomer breaks
    items:
      - Never write an order before payment succeeds.
      - A reservation expires; do not assume stock is held.
      - Every call carries the order id for tracing.
  - outro: Read the order service next
    note: Start with the Checkout API handler
```

## Common messages and their fixes

`reel validate` prints each problem as `file:line:column: message`, or `file: message` when the problem has no line. A YAML or unknown-key problem is reported before the rest, so fix those and run it again.

| Message | Fix |
|---|---|
| `unknown key "subtitle"` | Use only the keys in the tables above; a Title scene's second line is `note`. |
| `the hold "2" is not a duration; write it as 2s or 1500ms` | Add the unit: `hold: 2s`. |
| `the theme is "dark"; use "ink" or "paper"` | `ink` is dark, `paper` is light. |
| `the node "d" is never focused by a step, so it would never appear` | Put `d` in some Step's `focus`, or remove the Node. |
| `the edge "a>c" skips a node; an edge joins neighbouring nodes in a lane` | Go through the Node between them (`a>b>c`), or reorder the Lane. |
| `the edge "a>e" skips a lane; an edge joins nodes in adjacent lanes` | Put one of the Nodes in the middle Lane, or go through a Node there. |
| `the edge "b>a" runs against "a>b"; only one direction can be drawn between two nodes` | Keep one direction and say the reply in the Caption. |
| `the edge "cart" needs at least two nodes joined by ">", as in "a>b"` | An Edge needs two ids. To show one Node alone, put it in a Step's `focus`. |
| `no node is called "chekout" (did you mean "checkout"?)` | Fix the id; ids are the keys in `lanes`, not the labels. |
| `no edge goes from "b" to "c"` | Declare `b>c` in `edges`, or focus `b` and `c` as separate Chains. |
| `step 1 needs a caption (say)` | Give every Step a `say`. |
| `a points scene needs 1 to 5 items; this one has 0` | Add `items`, or split a long list into two Points scenes. |
| `the hold is 12s; the limit is 10s` | Shorten the hold, or split the Step. |
| `the caption "…" is 131 characters; the limit is 120` | Shorten it; aim for under about 70 characters. |
| a word or label that is wider than a Node, or text that does not fit | Shorten the text, use fewer Nodes in that Lane, or break a long word with a space. |
