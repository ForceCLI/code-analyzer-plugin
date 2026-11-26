import { useState } from "react";
import type { Props } from "./types";
import { format } from "./util";

export interface Item { id: string; label: string }

export default function App(props: Props) {
  const [count, setCount] = useState(0);
  const items: Item[] = props.items.map((i) => ({ ...i, label: format(i.label) }));
  return (
    <div className="app">
      <button onClick={() => setCount(count + 1)}>count is {count}</button>
      {items.map((item) => <span key={item.id}>{item.label}</span>)}
    </div>
  );
}
