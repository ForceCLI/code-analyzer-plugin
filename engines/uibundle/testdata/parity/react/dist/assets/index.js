import{useState as u}from"react";import{jsx as e,jsxs as t}from"react/jsx-runtime";var K=(k=>(k[k.Small=1]="Small",k[k.Big=2]="Big",k))(K||{});function f(s){return s.trim().toUpperCase()}const V="1.0.0";
function A(p){const[c,s]=u(0);const k=2;const n=p.items.map(i=>({...i,label:f(i.label)}));return t("div",{className:"app",children:[t("button",{onClick:()=>s(c+1),children:["count is ",c]}),n.map(i=>e("span",{children:i.label},i.id))]})}
export{A as default,V};
//# sourceMappingURL=index.js.map
