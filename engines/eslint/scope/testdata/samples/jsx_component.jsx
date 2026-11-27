import React, { useState } from 'react';
import * as UI from './ui';

export function Counter({ initial = 0, label }) {
    const [count, setCount] = useState(initial);
    const Inner = () => <span>{count}</span>;
    return (
        <UI.Panel title={label} {...{ count }}>
            <button onClick={() => setCount(count + 1)}>{label}</button>
            <Inner />
            <svg:rect xlink:href={label} />
            <this.Thing />
            <>{count > 0 && <b>{count}</b>}</>
        </UI.Panel>
    );
}
