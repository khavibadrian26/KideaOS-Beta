// SPDX-License-Identifier: Apache-2.0
// Static decorative drawing. All lettering and data live outside this SVG.
export function NasIllustration() {
  return (
    <svg className="horizon-machine" viewBox="0 0 300 206" aria-hidden="true" xmlns="http://www.w3.org/2000/svg">
     <defs>
      <linearGradient id="shell" x2="0.25" y2="1"><stop stopColor="#fcffff"/><stop offset=".25" stopColor="#d4e6fa"/><stop offset=".9" stopColor="#96abc4"/><stop offset="1" stopColor="#6683a3"/></linearGradient>
      <linearGradient id="sidecase" x2="1" y2=".5"><stop stopColor="#526c8c"/><stop offset=".1" stopColor="#96b2cd"/><stop offset=".83" stopColor="#aec7de"/><stop offset="1" stopColor="#89a6c3"/></linearGradient>
      <linearGradient id="topcase" x2="1" y2="0"><stop stopColor="#edf9ff"/><stop offset=".38" stopColor="white"/><stop offset="1" stopColor="#cbdff0"/></linearGradient>
      <linearGradient id="frontcase" x2=".32" y2="1"><stop stopColor="#566a80"/><stop offset=".3" stopColor="#2c3e52"/><stop offset="1" stopColor="#0a1425"/></linearGradient>
      <linearGradient id="drawer" x2="1" y2=".09"><stop stopColor="#8192a9"/><stop offset=".025" stopColor="#43566d"/><stop offset=".12" stopColor="#3e5064"/><stop offset=".85" stopColor="#1a2839"/><stop offset="1" stopColor="#0d192a"/></linearGradient>
      <radialGradient id="shade"><stop stopColor="#0e294d" stopOpacity=".48"/><stop offset="1" stopColor="#20496d" stopOpacity="0"/></radialGradient>
      <pattern id="vents" width="4.2" height="4.2" patternUnits="userSpaceOnUse"><circle cx="2" cy="2" r=".9" fill="#4e6a84"/></pattern>
      <g id="tray">
       <rect width="44" height="108" rx="5" fill="#081626" stroke="#65798c" strokeWidth=".6"/>
       <rect x="2" y="2" width="40" height="99" rx="4" fill="url(#drawer)"/>
       <rect x="7" y="7" width="30" height="78" rx="3" fill="url(#frontcase)" stroke="#182534"/>
       <path d="M8 10Q8 8 11 8H34" fill="none" stroke="#9bb3c4" opacity=".5"/>
       <rect x="14" y="14" width="16" height="2" rx="1" fill="#101b2d"/>
       <rect x="15" y="14.5" width="14" height="1" rx=".5" fill="#9dc7d9" opacity=".64"/>
       <rect x="13" y="75" width="18" height="5" rx="2" fill="#0a1522" stroke="#445368" strokeWidth=".7"/>
       <circle cx="22" cy="92" r="3" stroke="#66768a" fill="#162336"/><path stroke="#899aac" d="M20 92h4"/>
       <path stroke="#49576a" strokeWidth=".8" d="M6 104h32"/>
      </g>
     </defs>
     <ellipse cx="147" cy="173" rx="142" ry="26" fill="url(#shade)"/>
     <ellipse cx="144" cy="170" rx="109" ry="15" fill="url(#shade)"/>
     <path d="M53 157v12l14 1 8-5v-9m84 7v13l15 1 9-6v-10m47-25v12l8-3v-13" fill="#192c3e"/>
     <path d="M42 45q0-7 8-10l60-17q6-2 13-1l113 6q11 1 11 11v103q0 8-9 12l-56 24q-4 2-11 1L54 165q-12-1-12-13Z" fill="url(#shell)"/>
     <path d="M180 45l61-19q6 2 6 10v101q0 8-9 12l-56 24-6 1q8-3 8-12V55q0-7-4-10Z" fill="url(#sidecase)"/>
     <path d="M46 37l64-19q6-2 13-1l113 6q6 1 8 4l-63 20-7-2L54 37Z" fill="url(#topcase)"/>
     <g transform="matrix(1 .072 0 1 42 35)">
      <rect width="143" height="130" rx="12" fill="url(#shell)" stroke="#f2fcff" strokeWidth="1"/>
      <rect x="5" y="5" width="133" height="120" rx="9" fill="url(#frontcase)" stroke="#071321"/>
      <use href="#tray" x="12" y="11"/><use href="#tray" x="59" y="11"/>
      <path d="M108 9v111" stroke="#172639"/>
      <g fill="#75ffc5"><rect x="117" y="19" width="10" height="2.5" rx="1"/><rect x="117" y="28" width="10" height="2.5" rx="1"/><rect x="117" y="37" width="10" height="2.5" rx="1"/></g>
      <circle cx="122" cy="86" r="7.3" fill="#0b1728" stroke="#79beff" strokeWidth="1.4"/>
      <path d="M119.5 83a4 4 0 1 0 5 0m-2.5-2v4" stroke="#81d2ff" fill="none"/>
      <rect x="115" y="103" width="14" height="6" rx="1.5" fill="#071118" stroke="#748da6" strokeWidth=".8"/><path d="M117 105h10" stroke="#4da2ef" strokeWidth="2"/>
     </g>
     <g transform="matrix(.68 -.245 0 1 191 59)">
      <image href="/brand/kidea-mark.webp" x="17" y="6" width="44" height="42"/>
      <rect width="64" height="16" x="7" y="77" fill="url(#vents)"/>
     </g>
     <path d="M189 51l53-18" stroke="#e2f1ff" strokeWidth=".75"/>
    </svg>
  );
}

