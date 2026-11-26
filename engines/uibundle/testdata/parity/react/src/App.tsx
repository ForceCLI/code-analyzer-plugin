import { useState } from "react";
import "./styles.css";
import { format, Kind } from "./util";

export interface Item { id: string; label: string }

export default function App(props: any) {
  const [count, setCount] = useState(0);
  const kind = Kind.Big;
  const items: Item[] = props.items.map((i) => ({ ...i, label: format(i.label) }));
  return (
    <div className="app">
      <button onClick={() => setCount(count + 1)}>count is {count}</button>
      {items.map((item) => <span key={item.id}>{item.label}</span>)}
    </div>
  );
}
