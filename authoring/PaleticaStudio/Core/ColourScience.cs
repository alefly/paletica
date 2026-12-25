namespace PaleticaStudio.Core;

public static class ColourScience
{
    public static string Normalise(string value)
    {
        value=value.Trim().TrimStart('#');
        if(value.Length!=6 || !value.All(Uri.IsHexDigit)) throw new FormatException("Цвет должен быть записан как #RRGGBB.");
        return "#"+value.ToUpperInvariant();
    }
    public static Lab ToLab(string hex)
    {
        hex=Normalise(hex);
        return ToLab(Convert.ToByte(hex[1..3],16),Convert.ToByte(hex[3..5],16),Convert.ToByte(hex[5..7],16));
    }
    public static Lab ToLab(byte rr,byte gg,byte bb)
    {
        static double Linear(double c)=>c<=.04045?c/12.92:Math.Pow((c+.055)/1.055,2.4);
        static double F(double v)=>v>216.0/24389?Math.Cbrt(v):(24389.0/27*v+16)/116;
        var r=Linear(rr/255.0);var g=Linear(gg/255.0);var b=Linear(bb/255.0);
        var x=F((.4124564*r+.3575761*g+.1804375*b)/.95047);
        var y=F(.2126729*r+.7151522*g+.0721750*b);
        var z=F((.0193339*r+.1191920*g+.9503041*b)/1.08883);
        return new(116*y-16,500*(x-y),200*(y-z));
    }
    public static double Distance(Lab a,Lab b)=>Math.Pow(a.L-b.L,2)+.6*Math.Pow(a.A-b.A,2)+.6*Math.Pow(a.B-b.B,2);
    // CIEDE2000, kL=kC=kH=1 (Sharma/Wu/Dalal).
    public static double DeltaE(Lab a,Lab b)
    {
        const double rad=Math.PI/180;
        static double Deg(double a)=>a*180/Math.PI;
        var c1=Math.Sqrt(a.A*a.A+a.B*a.B);var c2=Math.Sqrt(b.A*b.A+b.B*b.B);var cm=(c1+c2)/2;
        var g=.5*(1-Math.Sqrt(Math.Pow(cm,7)/(Math.Pow(cm,7)+Math.Pow(25,7))));
        var a1=(1+g)*a.A;var a2=(1+g)*b.A;
        var cp1=Math.Sqrt(a1*a1+a.B*a.B);var cp2=Math.Sqrt(a2*a2+b.B*b.B);
        var h1=(Deg(Math.Atan2(a.B,a1))+360)%360;var h2=(Deg(Math.Atan2(b.B,a2))+360)%360;
        var dl=b.L-a.L;var dc=cp2-cp1;var dh=h2-h1;
        if(cp1*cp2==0)dh=0;else if(dh>180+1e-12)dh-=360;else if(dh< -180-1e-12)dh+=360;
        var dH=2*Math.Sqrt(cp1*cp2)*Math.Sin(dh*rad/2);
        var lm=(a.L+b.L)/2;cm=(cp1+cp2)/2;var hm=h1+h2;
        if(cp1*cp2!=0) {if(Math.Abs(h1-h2)<=180+1e-12)hm/=2;else if(hm<360)hm=(hm+360)/2;else hm=(hm-360)/2;}
        var t=1-.17*Math.Cos((hm-30)*rad)+.24*Math.Cos(2*hm*rad)+.32*Math.Cos((3*hm+6)*rad)-.20*Math.Cos((4*hm-63)*rad);
        var sl=1+.015*Math.Pow(lm-50,2)/Math.Sqrt(20+Math.Pow(lm-50,2));var sc=1+.045*cm;var sh=1+.015*cm*t;
        var theta=30*Math.Exp(-Math.Pow((hm-275)/25,2));
        var rt=-2*Math.Sqrt(Math.Pow(cm,7)/(Math.Pow(cm,7)+Math.Pow(25,7)))*Math.Sin(2*theta*rad);
        var l=dl/sl;var c=dc/sc;var h=dH/sh;
        return Math.Sqrt(Math.Max(0,l*l+c*c+h*h+rt*c*h));
    }
}
