export function BillingDrawing() {
  return (
    <svg className="billing-drawing" viewBox="0 0 760 490" fill="none" stroke="currentColor" aria-hidden="true" focusable="false">
      <g className="drawing-grid">
        {Array.from({ length: 17 }, (_, i) => <path key={i} d={`M-120 ${i * 40 - 260}l1000 500M-120 ${i * 40 + 240}l1000 -500`} />)}
      </g>
      <g strokeDasharray="4 6">
        <path d="M138 263V133M380 384V254M622 263V133M380 142V12" />
      </g>
      <g className="drawing-platform">
        {[290, 270, 250].map((y) => (
          <g key={y} transform={`translate(380 ${y})`}>
            <path d="M-242 0 0-121 242 0 242 9 0 130-242 9Z" />
            <path fill="none" d="M-242 0 0 121 242 0M0 121v9" />
          </g>
        ))}
      </g>
      <g transform="matrix(1 .5 -1 .5 380 129)" className="drawing-circuit">
        {[14, 26, 38, 50].map((n) => <path key={n} d={`M${n} 237v-54l42-42V88h108v-48h38`} />)}
        <path d="M8 62H128V20H232M8 75H144V33H230M118 238v-30h62v-60h52M130 238v-18h64v-58h38" />
      </g>
      {[[237,235,4],[380,306,3],[523,235,5]].map(([x, y, count]) => (
        <g key={x} transform={`translate(${x} ${y})`} className="drawing-machine">
          {Array.from({length: count}, (_, i) => (
            <g key={i} transform={`translate(0 ${-i*16})`}>
              <path d="M-54 0 0-27 54 0V13L0 40-54 13Z" />
              <path d="M-54 0 0 27 54 0M0 27v13M-45 10l11 5.5M10 28l32-16" fill="none" />
            </g>
          ))}
        </g>
      ))}
      <g transform="matrix(1 .5 -1 .5 380 5)" className="drawing-sheet">
        <path d="M0 0H212V212H0Z" />
        <path fill="none" d="M18 18H84M18 26H64M18 52H194M18 118H194M18 138H194M18 158H194M18 178H194M136 118V178M18 192H79M154 192H194" />
        <g strokeWidth="9">
          {[18,28,22,36,31,47,38,50,44,51,32,26].map((n,i) => <path key={i} d={`M${24+i*15} 108v-${n}`} />)}
        </g>
      </g>
      <g className="drawing-measures">
        <path d="M85 331l244 122M431 453l244-122M83 339l5-16M672 323l5 16M326 461l6-16M428 445l6 16" />
        {Array.from({length: 24}, (_,i) => <path key={i} d={`M${95+i*10} ${336+i*5}l-2 5M${665-i*10} ${336+i*5}l2 5`} />)}
      </g>
    </svg>
  );
}
