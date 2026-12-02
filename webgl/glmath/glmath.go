// Package glmath provides zero dependency 32 bit floating point vector and
// column major matrix math tailored for WebGL2 shaders and 3D scenes.
package glmath

import "math"

// DegToRad converts degrees to radians.
func DegToRad(deg float32) float32 {
	return deg * (math.Pi / 180.0)
}

// RadToDeg converts radians to degrees.
func RadToDeg(rad float32) float32 {
	return rad * (180.0 / math.Pi)
}

// Vec2 represents a 2D vector of float32 components.
type Vec2 struct {
	X, Y float32
}

// Add returns v + o.
func (v Vec2) Add(o Vec2) Vec2 {
	return Vec2{v.X + o.X, v.Y + o.Y}
}

// Sub returns v - o.
func (v Vec2) Sub(o Vec2) Vec2 {
	return Vec2{v.X - o.X, v.Y - o.Y}
}

// Scale returns v multiplied by s.
func (v Vec2) Scale(s float32) Vec2 {
	return Vec2{v.X * s, v.Y * s}
}

// Dot returns the dot product of v and o.
func (v Vec2) Dot(o Vec2) float32 {
	return v.X*o.X + v.Y*o.Y
}

// Len returns the Euclidean length of v.
func (v Vec2) Len() float32 {
	return float32(math.Hypot(float64(v.X), float64(v.Y)))
}

// Normalize returns a unit length vector pointing in the same direction as v,
// or the zero vector when v has zero length.
func (v Vec2) Normalize() Vec2 {
	l := v.Len()
	if l == 0 {
		return Vec2{}
	}
	inv := 1.0 / l
	return Vec2{v.X * inv, v.Y * inv}
}

// Vec3 represents a 3D vector of float32 components.
type Vec3 struct {
	X, Y, Z float32
}

// Add returns v + o.
func (v Vec3) Add(o Vec3) Vec3 {
	return Vec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z}
}

// Sub returns v - o.
func (v Vec3) Sub(o Vec3) Vec3 {
	return Vec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z}
}

// Scale returns v multiplied by s.
func (v Vec3) Scale(s float32) Vec3 {
	return Vec3{v.X * s, v.Y * s, v.Z * s}
}

// Dot returns the dot product of v and o.
func (v Vec3) Dot(o Vec3) float32 {
	return v.X*o.X + v.Y*o.Y + v.Z*o.Z
}

// Cross returns the cross product v x o.
func (v Vec3) Cross(o Vec3) Vec3 {
	return Vec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}

// Len returns the Euclidean length of v.
func (v Vec3) Len() float32 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return float32(math.Sqrt(x*x + y*y + z*z))
}

// Normalize returns a unit length vector pointing in the same direction as v,
// or the zero vector when v has zero length.
func (v Vec3) Normalize() Vec3 {
	l := v.Len()
	if l == 0 {
		return Vec3{}
	}
	inv := 1.0 / l
	return Vec3{v.X * inv, v.Y * inv, v.Z * inv}
}

// Lerp linearly interpolates between v (t=0) and o (t=1).
func (v Vec3) Lerp(o Vec3, t float32) Vec3 {
	return Vec3{
		v.X + (o.X-v.X)*t,
		v.Y + (o.Y-v.Y)*t,
		v.Z + (o.Z-v.Z)*t,
	}
}

// Vec4 represents a 4D vector of float32 components.
type Vec4 struct {
	X, Y, Z, W float32
}

// Add returns v + o.
func (v Vec4) Add(o Vec4) Vec4 {
	return Vec4{v.X + o.X, v.Y + o.Y, v.Z + o.Z, v.W + o.W}
}

// Sub returns v - o.
func (v Vec4) Sub(o Vec4) Vec4 {
	return Vec4{v.X - o.X, v.Y - o.Y, v.Z - o.Z, v.W - o.W}
}

// Scale returns v multiplied by s.
func (v Vec4) Scale(s float32) Vec4 {
	return Vec4{v.X * s, v.Y * s, v.Z * s, v.W * s}
}

// Dot returns the dot product of v and o.
func (v Vec4) Dot(o Vec4) float32 {
	return v.X*o.X + v.Y*o.Y + v.Z*o.Z + v.W*o.W
}

// Mat4 represents a 4x4 matrix stored in column major order for WebGL2.
// Element (row, col) sits at index col*4 + row.
type Mat4 [16]float32

// Array returns the underlying [16]float32 array for UniformMatrix4fv.
func (m Mat4) Array() [16]float32 {
	return m
}

// Identity returns the 4x4 identity matrix.
func Identity() Mat4 {
	return Mat4{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

// Translate returns a 4x4 translation matrix for (x, y, z).
func Translate(x, y, z float32) Mat4 {
	m := Identity()
	m[12] = x
	m[13] = y
	m[14] = z
	return m
}

// Scale returns a 4x4 scaling matrix for (x, y, z).
func Scale(x, y, z float32) Mat4 {
	return Mat4{
		x, 0, 0, 0,
		0, y, 0, 0,
		0, 0, z, 0,
		0, 0, 0, 1,
	}
}

// RotateX returns a rotation matrix around the X axis by rad radians.
func RotateX(rad float32) Mat4 {
	s, c := math.Sincos(float64(rad))
	sf, cf := float32(s), float32(c)
	return Mat4{
		1, 0, 0, 0,
		0, cf, sf, 0,
		0, -sf, cf, 0,
		0, 0, 0, 1,
	}
}

// RotateY returns a rotation matrix around the Y axis by rad radians.
func RotateY(rad float32) Mat4 {
	s, c := math.Sincos(float64(rad))
	sf, cf := float32(s), float32(c)
	return Mat4{
		cf, 0, -sf, 0,
		0, 1, 0, 0,
		sf, 0, cf, 0,
		0, 0, 0, 1,
	}
}

// RotateZ returns a rotation matrix around the Z axis by rad radians.
func RotateZ(rad float32) Mat4 {
	s, c := math.Sincos(float64(rad))
	sf, cf := float32(s), float32(c)
	return Mat4{
		cf, sf, 0, 0,
		-sf, cf, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

// RotateAxis returns a rotation matrix around an arbitrary axis by rad radians.
// If axis has zero length, Identity is returned.
func RotateAxis(axis Vec3, rad float32) Mat4 {
	n := axis.Normalize()
	if n == (Vec3{}) {
		return Identity()
	}
	s, c := math.Sincos(float64(rad))
	sf, cf := float32(s), float32(c)
	t := 1.0 - cf
	x, y, z := n.X, n.Y, n.Z
	return Mat4{
		t*x*x + cf, t*x*y + sf*z, t*x*z - sf*y, 0,
		t*x*y - sf*z, t*y*y + cf, t*y*z + sf*x, 0,
		t*x*z + sf*y, t*y*z - sf*x, t*z*z + cf, 0,
		0, 0, 0, 1,
	}
}

// Perspective returns a right handed perspective projection matrix for WebGL
// clip space (z in [-1, 1]). fovyRad is the vertical field of view in radians.
func Perspective(fovyRad, aspect, near, far float32) Mat4 {
	if fovyRad <= 0 || fovyRad >= math.Pi || aspect <= 0 || near <= 0 || far <= near {
		return Identity()
	}
	f := float32(1.0 / math.Tan(float64(fovyRad)*0.5))
	nf := 1.0 / (near - far)
	return Mat4{
		f / aspect, 0, 0, 0,
		0, f, 0, 0,
		0, 0, (far + near) * nf, -1,
		0, 0, 2 * far * near * nf, 0,
	}
}

// Ortho returns an orthographic projection matrix mapping [left, right],
// [bottom, top], [near, far] into WebGL clip space [-1, 1].
func Ortho(left, right, bottom, top, near, far float32) Mat4 {
	rl := right - left
	tb := top - bottom
	fn := far - near
	if rl == 0 || tb == 0 || fn == 0 {
		return Identity()
	}
	return Mat4{
		2 / rl, 0, 0, 0,
		0, 2 / tb, 0, 0,
		0, 0, -2 / fn, 0,
		-(right + left) / rl, -(top + bottom) / tb, -(far + near) / fn, 1,
	}
}

// Ortho2D returns a 2D pixel orthographic projection with origin at top left,
// +X right, +Y down, and near/far at [-1, 1].
func Ortho2D(width, height float32) Mat4 {
	return Ortho(0, width, height, 0, -1, 1)
}

// LookAt returns a right handed view matrix transforming world space points into
// camera space where eye sits at the origin looking toward center with up.
func LookAt(eye, center, up Vec3) Mat4 {
	f := center.Sub(eye).Normalize()
	if f == (Vec3{}) {
		return Translate(-eye.X, -eye.Y, -eye.Z)
	}
	s := f.Cross(up).Normalize()
	if s == (Vec3{}) {
		return Translate(-eye.X, -eye.Y, -eye.Z)
	}
	u := s.Cross(f)
	return Mat4{
		s.X, u.X, -f.X, 0,
		s.Y, u.Y, -f.Y, 0,
		s.Z, u.Z, -f.Z, 0,
		-s.Dot(eye), -u.Dot(eye), f.Dot(eye), 1,
	}
}

// Mul multiplies two 4x4 column major matrices (m * o).
func (m Mat4) Mul(o Mat4) Mat4 {
	var out Mat4
	for col := 0; col < 4; col++ {
		o0 := o[col*4+0]
		o1 := o[col*4+1]
		o2 := o[col*4+2]
		o3 := o[col*4+3]
		for row := 0; row < 4; row++ {
			out[col*4+row] = m[0*4+row]*o0 +
				m[1*4+row]*o1 +
				m[2*4+row]*o2 +
				m[3*4+row]*o3
		}
	}
	return out
}

// MulVec4 transforms a Vec4 by m (m * v).
func (m Mat4) MulVec4(v Vec4) Vec4 {
	return Vec4{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z + m[12]*v.W,
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z + m[13]*v.W,
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z + m[14]*v.W,
		W: m[3]*v.X + m[7]*v.Y + m[11]*v.Z + m[15]*v.W,
	}
}

// MulPoint transforms a 3D point assuming w=1 and performs perspective divide
// when the resulting w is nonzero and not 1.
func (m Mat4) MulPoint(p Vec3) Vec3 {
	v := m.MulVec4(Vec4{p.X, p.Y, p.Z, 1})
	if v.W != 0 && v.W != 1 {
		inv := 1.0 / v.W
		return Vec3{v.X * inv, v.Y * inv, v.Z * inv}
	}
	return Vec3{v.X, v.Y, v.Z}
}

// Transpose returns the transpose of m.
func (m Mat4) Transpose() Mat4 {
	return Mat4{
		m[0], m[4], m[8], m[12],
		m[1], m[5], m[9], m[13],
		m[2], m[6], m[10], m[14],
		m[3], m[7], m[11], m[15],
	}
}

// Mat3 returns the upper left 3x3 submatrix in column major order.
func (m Mat4) Mat3() [9]float32 {
	return [9]float32{
		m[0], m[1], m[2],
		m[4], m[5], m[6],
		m[8], m[9], m[10],
	}
}
