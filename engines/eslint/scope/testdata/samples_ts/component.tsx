import React, { useState } from 'react';
import type { Props } from './props';

export const Comp = <T,>({ title, items }: Props<T>) => {
    const [state, setState] = useState<number>(0);
    const Inner: React.FC = () => <span>{state}</span>;
    return (
        <div onClick={() => setState(state + 1)}>
            <Inner />
            <this.Thing />
            <svg:rect />
            <>{title}</>
            {items.map(item => <Item key={String(item)} value={item} />)}
        </div>
    );
};
function Item<T>({ value }: { value: T }) { return <b>{String(value)}</b>; }
