package glmath

import (
	"math"
	"testing"
)

const eps = 1e-4

func approx(a, b float32) bool {
	return math.Abs(float64(a-b)) <= eps
}

func assertVec3Near(t *testing.T, got, want Vec3) {
	t.Helper()
	if !approx(got.X, want.X) || !approx(got.Y, want.Y) || !approx(got.Z, want.Z) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func assertVec4Near(t *testing.T, got, want Vec4) {
	t.Helper()
	if !approx(got.X, want.X) || !approx(got.Y, want.Y) || !approx(got.Z, want.Z) || !approx(got.W, want.W) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func assertMat4Near(t *testing.T, got, want Mat4) {
	t.Helper()
	for i := range got {
		if !approx(got[i], want[i]) {
			t.Fatalf("index %d: got %v, want %v\nfull got:  %v\nfull want: %v", i, got[i], want[i], got, want)
		}
	}
}

func TestAngles(t *testing.T) {
	if !approx(DegToRad(180), math.Pi) {
		t.Fatalf("DegToRad(180) = %v, want pi", DegToRad(180))
	}
	if !approx(RadToDeg(math.Pi), 180) {
		t.Fatalf("RadToDeg(pi) = %v, want 180", RadToDeg(math.Pi))
	}
}

func TestVecOperations(t *testing.T) {
	v2a := Vec2{3, 4}
	v2b := Vec2{1, 2}
	if got := v2a.Add(v2b); got != (Vec2{4, 6}) {
		t.Fatalf("Vec2 Add = %+v", got)
	}
	if got := v2a.Sub(v2b); got != (Vec2{2, 2}) {
		t.Fatalf("Vec2 Sub = %+v", got)
	}
	if got := v2a.Scale(2); got != (Vec2{6, 8}) {
		t.Fatalf("Vec2 Scale = %+v", got)
	}
	if got := v2a.Dot(v2b); !approx(got, 11) {
		t.Fatalf("Vec2 Dot = %v", got)
	}
	if !approx(v2a.Len(), 5) {
		t.Fatalf("Vec2 Len = %v", v2a.Len())
	}
	n2 := v2a.Normalize()
	if !approx(n2.X, 0.6) || !approx(n2.Y, 0.8) {
		t.Fatalf("Vec2 Normalize = %+v", n2)
	}
	if got := (Vec2{}).Normalize(); got != (Vec2{}) {
		t.Fatalf("zero Vec2 Normalize = %+v", got)
	}

	v3a := Vec3{1, 0, 0}
	v3b := Vec3{0, 1, 0}
	assertVec3Near(t, v3a.Cross(v3b), Vec3{0, 0, 1})
	assertVec3Near(t, Vec3{0, 0, 0}.Lerp(Vec3{2, 4, 6}, 0.25), Vec3{0.5, 1, 1.5})
	if got := (Vec3{2, 3, 6}).Len(); !approx(got, 7) {
		t.Fatalf("Vec3 Len = %v", got)
	}
	if got := (Vec3{1, 2, 3}).Dot(Vec3{4, 5, 6}); !approx(got, 32) {
		t.Fatalf("Vec3 Dot = %v", got)
	}
	assertVec3Near(t, Vec3{0, 3, 4}.Normalize(), Vec3{0, 0.6, 0.8})

	v4 := Vec4{1, 2, 3, 4}
	if got := v4.Dot(Vec4{2, 0, 1, 2}); !approx(got, 13) {
		t.Fatalf("Vec4 Dot = %v", got)
	}
}

func TestMat4Transforms(t *testing.T) {
	p := Vec3{1, 2, 3}
	assertVec3Near(t, Identity().MulPoint(p), p)

	tr := Translate(10, -5, 2)
	assertVec3Near(t, tr.MulPoint(p), Vec3{11, -3, 5})

	sc := Scale(2, 3, 4)
	assertVec3Near(t, sc.MulPoint(p), Vec3{2, 6, 12})

	// Composition: Translate then Scale applies scale first to point (TR * p).
	comp := tr.Mul(sc)
	assertVec3Near(t, comp.MulPoint(Vec3{1, 1, 1}), Vec3{12, -2, 6})

	// Rotations by +90 degrees around each right handed axis.
	rx := RotateX(DegToRad(90))
	assertVec3Near(t, rx.MulPoint(Vec3{0, 1, 0}), Vec3{0, 0, 1})

	ry := RotateY(DegToRad(90))
	assertVec3Near(t, ry.MulPoint(Vec3{0, 0, 1}), Vec3{1, 0, 0})

	rz := RotateZ(DegToRad(90))
	assertVec3Near(t, rz.MulPoint(Vec3{1, 0, 0}), Vec3{0, 1, 0})

	ra := RotateAxis(Vec3{0, 2, 0}, DegToRad(90))
	assertMat4Near(t, ra, ry)
}

func TestProjectionsAndLookAt(t *testing.T) {
	// Ortho2D maps top left (0,0) to (-1, 1, 0) and bottom right (w,h) to (1, -1, 0).
	o2 := Ortho2D(800, 600)
	assertVec3Near(t, o2.MulPoint(Vec3{0, 0, 0}), Vec3{-1, 1, 0})
	assertVec3Near(t, o2.MulPoint(Vec3{800, 600, 0}), Vec3{1, -1, 0})
	assertVec3Near(t, o2.MulPoint(Vec3{400, 300, 0}), Vec3{0, 0, 0})

	// Perspective maps near plane z=-near to clip z=-1 and far plane z=-far to clip z=1.
	persp := Perspective(DegToRad(90), 1.0, 1.0, 10.0)
	assertVec3Near(t, persp.MulPoint(Vec3{0, 0, -1}), Vec3{0, 0, -1})
	assertVec3Near(t, persp.MulPoint(Vec3{0, 0, -10}), Vec3{0, 0, 1})
	// At fovy=90 deg, aspect=1, at z=-2, top edge y=+2 maps to NDC y=+1.
	assertVec3Near(t, persp.MulPoint(Vec3{2, 2, -2}), Vec3{1, 1, persp.MulPoint(Vec3{0, 0, -2}).Z})

	// LookAt puts center in front along -Z in camera space and eye at origin.
	view := LookAt(Vec3{0, 0, 5}, Vec3{0, 0, 0}, Vec3{0, 1, 0})
	assertVec3Near(t, view.MulPoint(Vec3{0, 0, 5}), Vec3{0, 0, 0})
	assertVec3Near(t, view.MulPoint(Vec3{0, 0, 0}), Vec3{0, 0, -5})
	assertVec3Near(t, view.MulPoint(Vec3{1, 2, 0}), Vec3{1, 2, -5})
}

func TestTransposeAndMat3(t *testing.T) {
	m := Mat4{
		1, 2, 3, 4,
		5, 6, 7, 8,
		9, 10, 11, 12,
		13, 14, 15, 16,
	}
	if m.Array() != [16]float32(m) {
		t.Fatal("Array mismatch")
	}
	tr := m.Transpose()
	want := Mat4{
		1, 5, 9, 13,
		2, 6, 10, 14,
		3, 7, 11, 15,
		4, 8, 12, 16,
	}
	assertMat4Near(t, tr, want)

	m3 := m.Mat3()
	want3 := [9]float32{1, 2, 3, 5, 6, 7, 9, 10, 11}
	if m3 != want3 {
		t.Fatalf("Mat3 = %v, want %v", m3, want3)
	}
	assertVec4Near(t, Identity().MulVec4(Vec4{3, 4, 5, 1}), Vec4{3, 4, 5, 1})
}

func TestHardenedVectorsMatricesAndEdgeCases(t *testing.T) {
	// Vec3 Add/Sub/Scale and zero Normalize.
	v3 := Vec3{1, 2, 3}
	assertVec3Near(t, v3.Add(Vec3{4, 5, 6}), Vec3{5, 7, 9})
	assertVec3Near(t, v3.Sub(Vec3{1, 1, 1}), Vec3{0, 1, 2})
	assertVec3Near(t, v3.Scale(2), Vec3{2, 4, 6})
	assertVec3Near(t, (Vec3{}).Normalize(), Vec3{})

	// Large Vec3.Len must not overflow intermediate float32 squares.
	huge := Vec3{X: 1e20, Y: 0, Z: 0}
	if got := huge.Len(); math.IsInf(float64(got), 0) || !approx(got/1e20, 1.0) {
		t.Fatalf("expected finite ~1e20 Vec3.Len, got %v", got)
	}

	// Non trivial RotateAxis around normalized (1, 1, 1) cycles axes: +X -> +Y -> +Z -> +X.
	rot120 := RotateAxis(Vec3{1, 1, 1}, DegToRad(120))
	assertVec3Near(t, rot120.MulPoint(Vec3{1, 0, 0}), Vec3{0, 1, 0})
	assertVec3Near(t, rot120.MulPoint(Vec3{0, 1, 0}), Vec3{0, 0, 1})
	assertVec3Near(t, rot120.MulPoint(Vec3{0, 0, 1}), Vec3{1, 0, 0})
	assertMat4Near(t, RotateAxis(Vec3{}, 1.0), Identity())

	// Non trivial LookAt rotated camera from +X looking at origin (+Z is to camera left: X=-1).
	viewX := LookAt(Vec3{5, 0, 0}, Vec3{0, 0, 0}, Vec3{0, 1, 0})
	assertVec3Near(t, viewX.MulPoint(Vec3{5, 0, 0}), Vec3{0, 0, 0})
	assertVec3Near(t, viewX.MulPoint(Vec3{0, 0, 0}), Vec3{0, 0, -5})
	assertVec3Near(t, viewX.MulPoint(Vec3{0, 0, 1}), Vec3{-1, 0, -5})

	// Degenerate LookAt (eye == center) and Perspective guards.
	assertMat4Near(t, LookAt(Vec3{1, 2, 3}, Vec3{1, 2, 3}, Vec3{0, 1, 0}), Translate(-1, -2, -3))
	assertMat4Near(t, Perspective(DegToRad(180), 1.5, 0.1, 10), Identity())
	assertMat4Near(t, Perspective(DegToRad(60), -1.0, 0.1, 10), Identity())
	assertMat4Near(t, Perspective(DegToRad(60), 1.0, 0, 10), Identity())

	// Dense Mat4 multiplication consistency with sequential MulPoint.
	a := Translate(1, 2, 3).Mul(RotateZ(DegToRad(45))).Mul(Scale(2, 3, 1))
	b := RotateX(DegToRad(30)).Mul(Translate(-2, 4, 1))
	pt := Vec3{3, -1, 2}
	assertVec3Near(t, a.Mul(b).MulPoint(pt), a.MulPoint(b.MulPoint(pt)))

	// MulPoint with w=0 outputs without dividing by zero.
	assertVec3Near(t, Identity().MulPoint(Vec3{2, 3, 4}), Vec3{2, 3, 4})
	zeroW := Mat4{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 0,
	}
	assertVec3Near(t, zeroW.MulPoint(Vec3{2, 3, 4}), Vec3{2, 3, 4})
}
