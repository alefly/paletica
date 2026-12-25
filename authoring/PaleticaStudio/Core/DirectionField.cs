namespace PaleticaStudio.Core;

public sealed class DirectionField
{
    const int Grid=36;
    readonly (double XX,double YY,double XY)[] cells=new (double,double,double)[Grid*Grid];
    public DirectionField(Lab[] labs,int n,CancellationToken token)
    {
        for(int gy=0;gy<Grid;gy++)for(int gx=0;gx<Grid;gx++)
        {
            token.ThrowIfCancellationRequested();int cx=(2*gx+1)*n/(2*Grid),cy=(2*gy+1)*n/(2*Grid),r=Math.Max(3,n*24/1000);double xx=0,yy=0,xy=0;
            for(int dy=-r;dy<=r;dy+=Math.Max(1,r/10))for(int dx=-r;dx<=r;dx+=Math.Max(1,r/10))
            {
                int x=Math.Clamp(cx+dx,1,n-2),y=Math.Clamp(cy+dy,1,n-2);var a=labs[y*n+x-1];var b=labs[y*n+x+1];var c=labs[(y-1)*n+x];var d=labs[(y+1)*n+x];
                double lx=b.L-a.L,ly=d.L-c.L,ax=b.A-a.A,ay=d.A-c.A,bx=b.B-a.B,by=d.B-c.B;
                xx+=lx*lx+.2*(ax*ax+bx*bx);yy+=ly*ly+.2*(ay*ay+by*by);xy+=lx*ly+.2*(ax*ay+bx*by);
            }
            cells[gy*Grid+gx]=(xx,yy,xy);
        }
    }
    public double At(double x,double y)
    {
        double fx=x*Grid-.5,fy=y*Grid-.5,tx=fx-Math.Floor(fx),ty=fy-Math.Floor(fy);int ix=(int)Math.Floor(fx),iy=(int)Math.Floor(fy);double xx=0,yy=0,xy=0;
        for(int dy=0;dy<=1;dy++)for(int dx=0;dx<=1;dx++){double w=(dx==0?1-tx:tx)*(dy==0?1-ty:ty);var v=cells[Math.Clamp(iy+dy,0,Grid-1)*Grid+Math.Clamp(ix+dx,0,Grid-1)];xx+=v.XX*w;yy+=v.YY*w;xy+=v.XY*w;}
        if(Math.Sqrt((xx-yy)*(xx-yy)+4*xy*xy)/Math.Max(1,xx+yy)<.12)return 0;
        double angle=.5*Math.Atan2(2*xy,xx-yy)*180/Math.PI+90;return (angle+180)%180;
    }
}
