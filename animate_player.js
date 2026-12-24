// Self-contained player. Coordinates use the source image's pixel grid.
function player(canvas, fx, source, matte, rig, settings) {
  const gl=canvas.getContext('webgl2',{alpha:false,antialias:false,preserveDrawingBuffer:true});
  if(!gl) throw Error('需要支持 WebGL 2 的浏览器，请打开硬件加速');
  const w=canvas.width=fx.width=source.naturalWidth,h=canvas.height=fx.height=source.naturalHeight;
  const prog=gl.createProgram();
  function shader(type,code){
    const s=gl.createShader(type); gl.shaderSource(s,'#version 300 es\n'+code); gl.compileShader(s);
    if(!gl.getShaderParameter(s,gl.COMPILE_STATUS)) throw Error(gl.getShaderInfoLog(s));
    gl.attachShader(prog,s); gl.deleteShader(s);
  }
  shader(gl.VERTEX_SHADER,`
  out vec2 uv;
  void main(){
    vec2 p=vec2((gl_VertexID<<1)&2,gl_VertexID&2);
    uv=vec2(p.x,1.-p.y); gl_Position=vec4(2.*p-1.,0.,1.);
  }`);
  shader(gl.FRAGMENT_SHADER,`
  precision highp float;
  in vec2 uv;
  out vec4 frag;
  uniform sampler2D photo,mask,sky;
  uniform vec2 size,gaze,tilt,slopes,activeEye;
  uniform vec4 leftEye,rightEye,mouth;
  uniform float breath,wind,blink,scene,original,talk,choke,soft;
  vec3 at(vec2 p){return texture(photo,p/size).rgb;}
  float fall(float x,float a,float b){return 1.-smoothstep(a,b,abs(x));}
  // Sample the matte in the same animated coordinate system as the artwork.
  float keyAlpha(vec2 pos){
    float a=texture(mask,pos/size).r;
    if(abs(choke)>.001){
      for(int k=0;k<8;k++){
        float angle=float(k)*.78539816;
        vec2 offset=abs(choke)*vec2(cos(angle),sin(angle));
        float other=texture(mask,(pos+offset)/size).r;
        a=choke>0.?min(a,other):max(a,other);
      }
    }
    // Preserve the drawn ink in moderately confident regions and limit
    // partial transparency to the narrow transition around the silhouette.
    float width=mix(.012,.41,soft);
    return smoothstep(.43-width,.43+width,a);
  }
  vec3 animateEye(vec2 p,vec4 eye,float slope,vec3 src){
    vec2 d=p-eye.xy;
    d.y-=slope*d.x;
    vec2 q=d/eye.zw;
    if(abs(q.x)>1.22||abs(q.y)>1.65)return src;
    float x=q.x, y=q.y;
    float band=fall(x,.59,.97)*fall(y,.60,.97);
    // Keep the iris core rigid, feather only over the surrounding sclera.
    vec3 color=at(p-gaze*eye.zw*vec2(.128,.077)*band);
    if(blink<.001)return color;
    float upper=-1.15+.58*x*x;
    float lower=1.0-.37*x*x;
    float line=.50-.34*x*x;
    float lid=mix(upper,line,blink);
    float rise=mix(lower,line,blink);
    float coverage=max(1.-smoothstep(lid-.08,lid+.025,y),smoothstep(rise-.035,rise+.09,y));
    float weight=fall(x,.82,1.10)*smoothstep(upper-.31,upper+.06,y)
               *(1.-smoothstep(lower-.07,lower+.23,y));
    float progress=smoothstep(0.,.28,blink);
    // Integrate a short swatch across the cheek, avoiding stretched line art.
    vec3 base=vec3(0.);
    for(int j=-4;j<=4;j++){
      float sx=float(j)*eye.z*.101;
      base+=at(eye.xy+vec2(sx,slope*sx+1.36*eye.w))/9.;
    }
    vec3 skin=base*mix(vec3(.84,.77,.76),vec3(1.),smoothstep(-1.25,.85,y));
    color=mix(color,skin,weight*coverage*progress);
    float pen=(.068+.027*abs(x))*fall(x,.63,1.09);
    float lash=(1.-smoothstep(pen*.5,pen+.037,abs(y-lid)))*fall(x,.82,1.10);
    return mix(color,vec3(.093,.048,.058),lash*progress);
  }
  void main(){
    vec2 p=uv*size;
    if(original>.5){frag=vec4(at(p),1.);return;}
    vec2 mid=(leftEye.xy+rightEye.xy)*.5;
    float span=rightEye.x-leftEye.x;
    vec2 f=(p-mid)/span;
    float chest=smoothstep(.56,1.75,f.y);
    float edge=fall(f.x,.77,2.05)*fall(f.y,1.5,3.2);
    float hair=smoothstep(.68,1.24,abs(f.x))*fall(f.y,.52,1.87);
    vec2 move=vec2(tilt.x-f.y*tilt.y,tilt.y+f.x*tilt.y)*fall(f.y,.55,1.75);
    move+=vec2(.45*chest*f.x,-.48-.7*chest)*breath;
    move+=vec2(1.,.25*sign(f.x))*hair*wind*(.62+.38*sin(f.y*5.+wind*45.));
    move*=span*edge;
    // A soft exterior guard fixes the distant plate while preserving the silhouette.
    vec2 stepUV=vec2(span*.064)/size;
    float guard=texture(mask,uv).r+texture(mask,uv+stepUV).r+texture(mask,uv-stepUV).r
      +texture(mask,uv+vec2(stepUV.x,-stepUV.y)).r+texture(mask,uv+vec2(-stepUV.x,stepUV.y)).r;
    vec2 v=p-move*(scene>.5?1.:smoothstep(0.,1.2,guard));
    vec2 m=(v-mouth.xy)/max(mouth.z,1.);
    v.y-=talk*mouth.z*clamp(m.y*1.55,-.125,.15)*fall(m.x,.37,1.03)*fall(m.y,.22,.72);
    vec3 color=at(v);
    if(activeEye.x>.5)color=animateEye(v,leftEye,slopes.x,color);
    if(activeEye.y>.5)color=animateEye(v,rightEye,slopes.y,color);
    if(scene>1.5){
      color=mix(vec3(0.,1.,0.),color,keyAlpha(v));
    }else if(scene>.5){
      vec3 bg=texture(sky,uv+tilt*.25).rgb;
      color=mix(bg,color,smoothstep(.085,.91,texture(mask,v/size).r));
    }
    frag=vec4(color,1.);
  }`);
  gl.linkProgram(prog);
  if(!gl.getProgramParameter(prog,gl.LINK_STATUS))throw Error(gl.getProgramInfoLog(prog));
  gl.useProgram(prog); gl.viewport(0,0,w,h);
  const uniforms={}, textures=[];
  function loc(n){return uniforms[n]??=gl.getUniformLocation(prog,n)}
  function set(n,...v){gl['uniform'+v.length+'f'](loc(n),...v)}
  function upload(n,img,i){
    const t=gl.createTexture(); textures.push(t); gl.activeTexture(gl.TEXTURE0+i); gl.bindTexture(gl.TEXTURE_2D,t);
    gl.texParameteri(gl.TEXTURE_2D,gl.TEXTURE_MIN_FILTER,gl.LINEAR);
    for(const a of [gl.TEXTURE_WRAP_S,gl.TEXTURE_WRAP_T])gl.texParameteri(gl.TEXTURE_2D,a,gl.CLAMP_TO_EDGE);
    gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,img);
    gl.uniform1i(loc(n),i);
  }
  let seed=5239;
  function rnd(){seed=(Math.imul(seed,1664525)+1013904223)>>>0;return seed/4294967296}
  function city(){
    const c=document.createElement('canvas');c.width=w;c.height=h;
    const a=c.getContext('2d');a.scale(w/1200,h/800);
    const gradient=a.createLinearGradient(0,0,0,800);
    ['#14152f','#4c4174','#e18171','#32304e','#141528'].forEach((color,i)=>gradient.addColorStop(i/4,color));
    a.fillStyle=gradient;a.fillRect(0,0,1200,800);
    a.fillStyle='#ffeecc';a.shadowColor='#ffdeb8';a.shadowBlur=34;a.beginPath();a.arc(189,198,44,0,7);a.fill();a.shadowBlur=0;
    for(let i=0;i<150;i++){
      a.fillStyle='rgba(255,220,209,.14)';a.fillRect(rnd()*1200,230+rnd()*184,rnd()*100,1+rnd()*4)
    }
    for(let j=0;j<3;j++){
      for(let x=-40;x<1200;){
        const bw=40+rnd()*98,y=295+117*j+rnd()*174;
        a.fillStyle=['#644967','#373154','#191c36'][j];
        a.fillRect(x,y,bw,800-y);a.fillRect(x+12,y-16,bw/3,20); a.fillRect(x+16,y-58,2,60);
        for(let u=x+7;u<x+bw-9;u+=13)for(let v=y+10;v<800;v+=18){
          if(rnd()<.52)continue;
          a.fillStyle=rnd()<.42?'#99c8fc88':'#ffce8eaa';a.fillRect(u,v,7,9);
        }
        x+=bw+3;
      }
    }
    a.strokeStyle='#151428';a.fillStyle=a.strokeStyle;a.fillRect(1083,99,14,701);
    for(let i=0;i<5;i++){
      a.fillRect(1040,125+i*32,105,6);
      a.beginPath();a.lineWidth=1+i*.42;a.moveTo(-10,24+i*19);a.quadraticCurveTo(550,340+i*20,1090,125+i*32);a.lineTo(1210,98+i*27);a.stroke()
    }
    return c;
  }
  upload('photo',source,0);upload('mask',matte,1);upload('sky',city(),2);set('size',w,h);
  const ctx=fx.getContext('2d');
  const particles=Array.from({length:128},()=>[rnd(),rnd(),rnd()]);
  function atmosphere(t,effect,loop){
    ctx.clearRect(0,0,w,h);
    if(!effect)return;
    const rain=effect===2;
    ctx.save();ctx.globalCompositeOperation='lighter';
    particles.forEach(([x,y,z],i)=>{
      if(!rain&&i>44)return;
      const speed=loop?(rain?(4+Math.floor(z*5))/5:-.2):(rain?.7+z:-.026-.069*z);
      const v=(y+t*speed%1+1)%1;
      const u=(x+(rain?-.09*v:.046*Math.sin((loop?2*Math.PI/5:1.4)*t+y*42)) +1)%1;
      const r=(.5+z*z*2.5)*h/630;
      ctx.globalAlpha=(.2+.55*z)*Math.sin(v*Math.PI)*(.74+.26*Math.sin(i+t*(loop?4*Math.PI/5:3)));
      if(rain){
        ctx.strokeStyle='#c5dbff';ctx.lineWidth=r*.4;ctx.beginPath();ctx.moveTo(u*w,v*h);
        ctx.lineTo(u*w-r*2.5,v*h+r*18);ctx.stroke();
      }else{
        const g=ctx.createRadialGradient(u*w,v*h,0,u*w,v*h,r*3.4);
        g.addColorStop(0,'#fff5af');g.addColorStop(.26,'#ff9231');g.addColorStop(1,'#ff4b0000');
        ctx.fillStyle=g;ctx.fillRect(u*w-r*4,v*h-r*4,r*8,r*8);
      }
    });ctx.restore()
  }
  function render(t,mouse=null,original=false,forced=null,loop=false){
    const s=settings,[a,b]=rig.eyes;
    set('leftEye',...a.slice(0,4));set('rightEye',...b.slice(0,4));set('slopes',a[4],b[4]);
    set('activeEye',a[5],b[5]);set('mouth',...rig.mouth);
    const phase=(t+.1)%(loop?5/Math.max(1,Math.round(s.bpm/12)):60/Math.max(1,s.bpm));
    const close=Math.max(0,1-Math.abs(phase-.95)/.146);
    const blink=forced??(s.bpm?close*close*(3-2*close):0);
    const [x,y]=mouse??[Math.tanh(3*Math.sin(t*(loop?2*Math.PI/5:1.33)))*.77,.53*Math.cos(t*(loop?4*Math.PI/5:1.81))];
    set('gaze',x*s.gaze/100,y*s.gaze/100);
    const cycle=t*2*Math.PI/5;
    const wave=(freq,harmonic,offset=0)=>Math.sin((loop?cycle*harmonic:t*freq)+offset);
    set('tilt',(.012*wave(.96,1)+.014*x)*s.sway/65,(.009*wave(1.87,2)+.005*y)*s.sway/65);
    set('breath',wave(1.67,1)*s.breath*.00043);set('wind',wave(2.44,2,-.7)*s.hair*.00059);
    set('talk',s.talk/100*(.5+.5*wave(11,9)*wave(3,2,Math.PI/2)));
    set('blink',blink);set('original',+original);set('scene',s.scene);
    set('choke',s.choke);set('soft',s.soft/100);
    gl.drawArrays(gl.TRIANGLES,0,3);atmosphere(t,original||s.scene===2?0:s.effect,loop)
  }
  return {render,dispose(){textures.forEach(t=>gl.deleteTexture(t));gl.deleteProgram(prog)}};
}
