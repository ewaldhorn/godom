(function () {
  "use strict";
  if (globalThis.godomWebGLFlush) return;

  const _states = new WeakMap();
  const _decoder = new TextDecoder();
  const _mat3 = new Float32Array(9);
  const _mat4 = new Float32Array(16);

  function getState(gl) {
    let st = _states.get(gl);
    if (!st) {
      st = {
        buffers: new Map(),
        vaos: new Map(),
        programs: new Map(),
        textures: new Map(),
        fbos: new Map(),
        rbos: new Map(),
        uniforms: new Map(),
        programUniforms: new Map(),
        sources: new Map(),
      };
      _states.set(gl, st);
    }
    return st;
  }

  function typedView(bytes, offset, byteLen, typ) {
    let elemSize = 1;
    switch (typ) {
      case 0x1406:
      case 0x1405:
      case 0x1404:
      case 0x84FA:
        elemSize = 4;
        break;
      case 0x1403:
      case 0x1402:
      case 0x140B:
        elemSize = 2;
        break;
    }
    if (byteLen % elemSize !== 0) {
      console.warn("godomWebGLFlush: unaligned byteLen", byteLen, "for type", typ);
      return null;
    }
    const ab = bytes.slice(offset, offset + byteLen).buffer;
    switch (typ) {
      case 0x1406: return new Float32Array(ab);
      case 0x1403:
      case 0x140B: return new Uint16Array(ab);
      case 0x1405:
      case 0x84FA: return new Uint32Array(ab);
      case 0x1402: return new Int16Array(ab);
      case 0x1404: return new Int32Array(ab);
      case 0x1400: return new Int8Array(ab);
      default: return new Uint8Array(ab);
    }
  }

  globalThis.godomWebGLRegisterProgram = function (gl, id, prog) {
    if (!gl) return;
    getState(gl).programs.set(id, prog);
  };

  globalThis.godomWebGLGetUniformBlockIndex = function (gl, pid, name) {
    if (!gl) return 0xFFFFFFFF;
    const prog = getState(gl).programs.get(pid);
    if (!prog || typeof gl.getUniformBlockIndex !== "function") return 0xFFFFFFFF;
    return gl.getUniformBlockIndex(prog, name);
  };

  globalThis.godomWebGLHasTexture = function (gl, id) {
    if (!gl) return false;
    return getState(gl).textures.has(id);
  };

  globalThis.godomWebGLRegisterSource = function (gl, id, src) {
    if (!gl) return;
    getState(gl).sources.set(id, src);
  };

  globalThis.godomWebGLUnregisterSource = function (gl, id) {
    if (!gl) return;
    getState(gl).sources.delete(id);
  };

  globalThis.godomWebGLFlush = function (gl, bytes, byteLen, debug) {
    if (!gl || !bytes || byteLen <= 0) return;
    const st = getState(gl);
    const view = new DataView(bytes.buffer, bytes.byteOffset, byteLen);
    let p = 0;

    const u8 = () => bytes[p++];
    const u16 = () => { const v = view.getUint16(p, true); p += 2; return v; };
    const u32 = () => { const v = view.getUint32(p, true); p += 4; return v; };
    const i32 = () => { const v = view.getInt32(p, true); p += 4; return v; };
    const f32 = () => { const v = view.getFloat32(p, true); p += 4; return v; };
    const str = () => {
      const n = u16();
      const s = _decoder.decode(new Uint8Array(bytes.buffer, bytes.byteOffset + p, n));
      p += n;
      return s;
    };

    try {
      while (p < byteLen) {
        const op = bytes[p++];
        switch (op) {
          case 0x01: st.buffers.set(u32(), gl.createBuffer()); break;
          case 0x02: { const id = u32(); const o = st.buffers.get(id); if (o) { gl.deleteBuffer(o); st.buffers.delete(id); } break; }
          case 0x03: st.vaos.set(u32(), gl.createVertexArray()); break;
          case 0x04: { const id = u32(); const o = st.vaos.get(id); if (o) { gl.deleteVertexArray(o); st.vaos.delete(id); } break; }
          case 0x05: st.textures.set(u32(), gl.createTexture()); break;
          case 0x06: { const id = u32(); const o = st.textures.get(id); if (o) { gl.deleteTexture(o); st.textures.delete(id); } break; }
          case 0x07: st.fbos.set(u32(), gl.createFramebuffer()); break;
          case 0x08: { const id = u32(); const o = st.fbos.get(id); if (o) { gl.deleteFramebuffer(o); st.fbos.delete(id); } break; }
          case 0x09: st.rbos.set(u32(), gl.createRenderbuffer()); break;
          case 0x0A: { const id = u32(); const o = st.rbos.get(id); if (o) { gl.deleteRenderbuffer(o); st.rbos.delete(id); } break; }
          case 0x0B: {
            const id = u32();
            const o = st.programs.get(id);
            if (o) {
              gl.deleteProgram(o);
              st.programs.delete(id);
            }
            const uids = st.programUniforms.get(id);
            if (uids) {
              for (const uid of uids) st.uniforms.delete(uid);
              st.programUniforms.delete(id);
            }
            break;
          }
          case 0x0C: {
            const uid = u32(), pid = u32(), name = str();
            const prog = st.programs.get(pid);
            if (prog) {
              st.uniforms.set(uid, gl.getUniformLocation(prog, name));
              let uids = st.programUniforms.get(pid);
              if (!uids) {
                uids = new Set();
                st.programUniforms.set(pid, uids);
              }
              uids.add(uid);
            }
            break;
          }

          case 0x10: gl.viewport(i32(), i32(), i32(), i32()); break;
          case 0x11: gl.scissor(i32(), i32(), i32(), i32()); break;
          case 0x12: gl.clearColor(f32(), f32(), f32(), f32()); break;
          case 0x13: gl.clearDepth(f32()); break;
          case 0x14: gl.clear(u32()); break;
          case 0x15: gl.enable(u32()); break;
          case 0x16: gl.disable(u32()); break;
          case 0x17: gl.blendFunc(u32(), u32()); break;
          case 0x18: gl.blendFuncSeparate(u32(), u32(), u32(), u32()); break;
          case 0x19: gl.blendEquation(u32()); break;
          case 0x1A: gl.depthFunc(u32()); break;
          case 0x1B: gl.depthMask(u8() !== 0); break;
          case 0x1C: gl.cullFace(u32()); break;
          case 0x1D: gl.frontFace(u32()); break;
          case 0x1E: gl.colorMask(u8() !== 0, u8() !== 0, u8() !== 0, u8() !== 0); break;
          case 0x1F: gl.pixelStorei(u32(), i32()); break;

          case 0x20: { const target = u32(), id = u32(); gl.bindBuffer(target, id === 0 ? null : (st.buffers.get(id) || null)); break; }
          case 0x21: { const target = u32(), idx = u32(), id = u32(); gl.bindBufferBase(target, idx, id === 0 ? null : (st.buffers.get(id) || null)); break; }
          case 0x22: gl.bufferData(u32(), u32(), u32()); break;
          case 0x23: {
            const target = u32(), usage = u32(), n = u32();
            if (n === 0) {
              gl.bufferData(target, 0, usage);
            } else {
              gl.bufferData(target, bytes, usage, p, n);
            }
            p += n;
            break;
          }
          case 0x24: {
            const target = u32(), dstOffset = u32(), n = u32();
            if (n > 0) {
              gl.bufferSubData(target, dstOffset, bytes, p, n);
            }
            p += n;
            break;
          }
          case 0x25: { const id = u32(); gl.bindVertexArray(id === 0 ? null : (st.vaos.get(id) || null)); break; }
          case 0x26: gl.enableVertexAttribArray(u32()); break;
          case 0x27: gl.disableVertexAttribArray(u32()); break;
          case 0x28: gl.vertexAttribPointer(u32(), i32(), u32(), u8() !== 0, i32(), i32()); break;
          case 0x29: gl.vertexAttribIPointer(u32(), i32(), u32(), i32(), i32()); break;
          case 0x2A: gl.vertexAttribDivisor(u32(), u32()); break;

          case 0x30: { const id = u32(); gl.useProgram(id === 0 ? null : (st.programs.get(id) || null)); break; }
          case 0x31: { const loc = st.uniforms.get(u32()); const x = i32(); if (loc) gl.uniform1i(loc, x); break; }
          case 0x32: { const loc = st.uniforms.get(u32()); const x = f32(); if (loc) gl.uniform1f(loc, x); break; }
          case 0x33: { const loc = st.uniforms.get(u32()); const x = f32(), y = f32(); if (loc) gl.uniform2f(loc, x, y); break; }
          case 0x34: { const loc = st.uniforms.get(u32()); const x = f32(), y = f32(), z = f32(); if (loc) gl.uniform3f(loc, x, y, z); break; }
          case 0x35: { const loc = st.uniforms.get(u32()); const x = f32(), y = f32(), z = f32(), w = f32(); if (loc) gl.uniform4f(loc, x, y, z, w); break; }
          case 0x36: {
            const loc = st.uniforms.get(u32());
            const tr = u8() !== 0;
            for (let i = 0; i < 9; i++) _mat3[i] = f32();
            if (loc) gl.uniformMatrix3fv(loc, tr, _mat3);
            break;
          }
          case 0x37: {
            const loc = st.uniforms.get(u32());
            const tr = u8() !== 0;
            for (let i = 0; i < 16; i++) _mat4[i] = f32();
            if (loc) gl.uniformMatrix4fv(loc, tr, _mat4);
            break;
          }
          case 0x38: {
            const prog = st.programs.get(u32());
            const blockIdx = u32(), binding = u32();
            if (prog) gl.uniformBlockBinding(prog, blockIdx, binding);
            break;
          }

          case 0x40: gl.activeTexture(u32()); break;
          case 0x41: { const target = u32(), id = u32(); gl.bindTexture(target, id === 0 ? null : (st.textures.get(id) || null)); break; }
          case 0x42: gl.texParameteri(u32(), u32(), i32()); break;
          case 0x43: {
            const target = u32(), level = i32(), internalFormat = i32(), width = i32(), height = i32(), border = i32(), format = u32(), typ = u32(), n = u32();
            if (n === 0) {
              gl.texImage2D(target, level, internalFormat, width, height, border, format, typ, null);
            } else if (typ === 0x1401) {
              gl.texImage2D(target, level, internalFormat, width, height, border, format, typ, bytes.subarray(p, p + n));
            } else {
              const tv = typedView(bytes, p, n, typ);
              if (tv) gl.texImage2D(target, level, internalFormat, width, height, border, format, typ, tv);
            }
            p += n;
            break;
          }
          case 0x44: {
            const target = u32(), level = i32(), xoff = i32(), yoff = i32(), width = i32(), height = i32(), format = u32(), typ = u32(), n = u32();
            if (n > 0) {
              if (typ === 0x1401) {
                gl.texSubImage2D(target, level, xoff, yoff, width, height, format, typ, bytes.subarray(p, p + n));
              } else {
                const tv = typedView(bytes, p, n, typ);
                if (tv) gl.texSubImage2D(target, level, xoff, yoff, width, height, format, typ, tv);
              }
            }
            p += n;
            break;
          }
          case 0x45: {
            const target = u32(), level = i32(), internalFormat = i32(), format = u32(), typ = u32(), srcID = u32();
            const src = st.sources.get(srcID);
            if (src) gl.texImage2D(target, level, internalFormat, format, typ, src);
            break;
          }
          case 0x46: {
            const target = u32(), level = i32(), xoff = i32(), yoff = i32(), format = u32(), typ = u32(), srcID = u32();
            const src = st.sources.get(srcID);
            if (src) gl.texSubImage2D(target, level, xoff, yoff, format, typ, src);
            break;
          }
          case 0x47: gl.generateMipmap(u32()); break;
          case 0x48: { const target = u32(), id = u32(); gl.bindFramebuffer(target, id === 0 ? null : (st.fbos.get(id) || null)); break; }
          case 0x49: { const target = u32(), att = u32(), textarget = u32(), texID = u32(), level = i32(); gl.framebufferTexture2D(target, att, textarget, texID === 0 ? null : (st.textures.get(texID) || null), level); break; }
          case 0x4A: { const target = u32(), id = u32(); gl.bindRenderbuffer(target, id === 0 ? null : (st.rbos.get(id) || null)); break; }
          case 0x4B: gl.renderbufferStorage(u32(), u32(), i32(), i32()); break;
          case 0x4C: { const target = u32(), att = u32(), rbTarget = u32(), rbID = u32(); gl.framebufferRenderbuffer(target, att, rbTarget, rbID === 0 ? null : (st.rbos.get(rbID) || null)); break; }

          case 0x50: gl.drawArrays(u32(), i32(), i32()); break;
          case 0x51: gl.drawElements(u32(), i32(), u32(), i32()); break;
          case 0x52: gl.drawArraysInstanced(u32(), i32(), i32(), i32()); break;
          case 0x53: gl.drawElementsInstanced(u32(), i32(), u32(), i32(), i32()); break;

          default:
            console.warn("godomWebGLFlush: unknown opcode", op);
            return;
        }
        if (debug) {
          const err = gl.getError();
          if (err !== 0) {
            console.warn("godomWebGLFlush: GL error", err, "after opcode", op);
          }
        }
      }
    } catch (err) {
      console.warn("godomWebGLFlush error:", err);
    }
  };
})();
